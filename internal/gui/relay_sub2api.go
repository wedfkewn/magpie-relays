package gui

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

var relayHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type sub2APIEnvelope struct {
	Code    any             `json:"code"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message"`
}

func sub2APICodeOK(code any) bool {
	switch v := code.(type) {
	case float64:
		return v == 0
	case int:
		return v == 0
	case int64:
		return v == 0
	case string:
		return v == "0"
	default:
		return false
	}
}

func applyRelayAuthHeaders(req *http.Request, auth RelayAuth, extraHeader, userID string) {
	if tok := strings.TrimSpace(auth.Token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if ck := strings.TrimSpace(auth.Cookies); ck != "" {
		req.Header.Set("Cookie", ck)
	}
	if extraHeader != "" && strings.TrimSpace(userID) != "" {
		req.Header.Set(extraHeader, strings.TrimSpace(userID))
	}
}

func sub2APIDoJSON(method, targetURL string, auth RelayAuth, body any, headers map[string]string, failMsg string) (json.RawMessage, error) {
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, errors.New(failMsg)
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, targetURL, bodyReader)
	if err != nil {
		return nil, errors.New(failMsg)
	}
	applyRelayAuthHeaders(req, auth, "", "")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := relayHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s（%v）", failMsg, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, errRelayUnauthorized
		}
		return nil, fmt.Errorf("%s（HTTP %d）", failMsg, resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, errors.New(failMsg)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}
	var env sub2APIEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, errors.New(failMsg)
	}
	if !sub2APICodeOK(env.Code) {
		if env.Message != "" {
			return nil, errors.New(env.Message)
		}
		return nil, errors.New(failMsg)
	}
	return env.Data, nil
}

type sub2APIAdapter struct{}

func (sub2APIAdapter) FetchProfile(site RelaySite, auth RelayAuth) (*RelayProfile, error) {
	data, err := sub2APIDoJSON(http.MethodGet, site.BaseURL+"/api/v1/auth/me", auth, nil, nil, "读取账号信息失败")
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errors.New("解析账号信息失败")
	}
	p := &RelayProfile{
		Username:  firstString(raw, "username", "user_name", "nickname", "name"),
		UserID:    firstIDString(raw, "user_id", "id", "uid"),
		Email:     firstString(raw, "email"),
		AvatarURL: firstString(raw, "avatar_url", "avatar"),
		CreatedAt: firstString(raw, "created_at", "createdAt"),
		Checkin:   &RelayCheckinStatus{Supported: false},
	}
	if bal, ok := firstFloat(raw, "balance"); ok {
		p.Balance = &bal
	}
	if conc, ok := firstUint64(raw, "concurrency"); ok {
		p.Concurrency = &conc
	}
	return p, nil
}

func (sub2APIAdapter) FetchCatalog(site RelaySite, auth RelayAuth) ([]RelayCatalogGroup, error) {
	failMsg := "无法读取模型目录，请重试"
	availData, err := sub2APIDoJSON(http.MethodGet, site.BaseURL+"/api/v1/groups/available", auth, nil, nil, failMsg)
	if err != nil {
		return nil, err
	}
	var avail []struct {
		ID uint64 `json:"id"`
	}
	if err := json.Unmarshal(availData, &avail); err != nil {
		return nil, errors.New(failMsg)
	}
	allowed := make(map[uint64]bool, len(avail))
	for _, g := range avail {
		allowed[g.ID] = true
	}
	plazaData, err := sub2APIDoJSON(http.MethodGet, site.BaseURL+"/api/v1/model-plaza", auth, nil, nil, failMsg)
	if err != nil {
		return nil, err
	}
	var plaza struct {
		Groups []RelayCatalogGroup `json:"groups"`
	}
	if err := json.Unmarshal(plazaData, &plaza); err != nil {
		return nil, errors.New(failMsg)
	}
	var out []RelayCatalogGroup
	for _, g := range plaza.Groups {
		if allowed[g.ID] && len(g.Models) > 0 {
			out = append(out, g)
		}
	}
	return out, nil
}

func parseSub2APIKeysPayload(data json.RawMessage) []RelayAPIKey {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		var obj map[string]json.RawMessage
		if err2 := json.Unmarshal(data, &obj); err2 != nil {
			return nil
		}
		for _, k := range []string{"items", "list", "keys"} {
			if raw, ok := obj[k]; ok {
				if err3 := json.Unmarshal(raw, &items); err3 == nil {
					break
				}
			}
		}
	}
	out := make([]RelayAPIKey, 0, len(items))
	for _, item := range items {
		keyVal := firstString(item, "key", "api_key", "apiKey", "token")
		if keyVal == "" {
			continue
		}
		k := RelayAPIKey{
			Name:      firstString(item, "name"),
			Key:       keyVal,
			Masked:    strings.Contains(keyVal, "*"),
			Status:    firstString(item, "status"),
			CreatedAt: firstString(item, "created_at", "createdAt"),
		}
		if id, ok := firstUint64(item, "id"); ok {
			k.ID = &id
		}
		if gid, ok := firstUint64(item, "group_id", "groupId"); ok {
			k.GroupID = &gid
		} else if grp, ok := item["group"].(map[string]any); ok {
			if gid, ok := firstUint64(grp, "id"); ok {
				k.GroupID = &gid
			}
		}
		k.GroupName = firstString(item, "group_name", "groupName")
		if k.GroupName == "" {
			if grp, ok := item["group"].(map[string]any); ok {
				k.GroupName = firstString(grp, "name")
			}
		}
		out = append(out, k)
	}
	return out
}

func (sub2APIAdapter) ListKeys(site RelaySite, auth RelayAuth) ([]RelayAPIKey, error) {
	data, err := sub2APIDoJSON(http.MethodGet, site.BaseURL+"/api/v1/keys", auth, nil, nil, "无法读取 API Key，请重试")
	if err != nil {
		return nil, err
	}
	return parseSub2APIKeysPayload(data), nil
}

func (sub2APIAdapter) RevealKey(site RelaySite, auth RelayAuth, id uint64) (string, error) {
	keys, err := (sub2APIAdapter{}).ListKeys(site, auth)
	if err != nil {
		return "", err
	}
	for _, k := range keys {
		if k.ID != nil && *k.ID == id && !k.Masked {
			return k.Key, nil
		}
	}
	return "", errors.New("未找到完整的 API Key")
}

func (sub2APIAdapter) CreateKey(site RelaySite, auth RelayAuth, req RelayCreateKeyReq) (string, error) {
	model := strings.TrimSpace(req.Model)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = site.Name + " " + model
	}
	var rb [16]byte
	_, _ = rand.Read(rb[:])
	idem := fmt.Sprintf("%x-%x-%x-%x-%x", rb[0:4], rb[4:6], rb[6:8], rb[8:10], rb[10:16])
	data, err := sub2APIDoJSON(
		http.MethodPost,
		site.BaseURL+"/api/v1/keys",
		auth,
		map[string]any{"name": name, "group_id": req.GroupID},
		map[string]string{"Idempotency-Key": idem},
		"无法创建 API Key，请重试",
	)
	if err != nil {
		return "", err
	}
	var created struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(data, &created); err != nil || strings.TrimSpace(created.Key) == "" {
		return "", errors.New("面板未返回模型密钥")
	}
	return strings.TrimSpace(created.Key), nil
}

func (sub2APIAdapter) RenameKey(site RelaySite, auth RelayAuth, id uint64, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("API Key 名称不能为空")
	}
	return (sub2APIAdapter{}).UpdateKey(site, auth, RelayUpdateKeyReq{ID: id, Name: &trimmed})
}

func (sub2APIAdapter) UpdateKey(site RelaySite, auth RelayAuth, req RelayUpdateKeyReq) error {
	if req.UnlimitedQuota != nil || req.RemainQuotaUSD != nil || req.ExpiredTime != nil {
		return errors.New("Sub2API 面板暂不支持修改 Key 额度或过期时间")
	}
	payload := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return errors.New("API Key 名称不能为空")
		}
		payload["name"] = name
	}
	if req.Status != nil {
		s := strings.ToLower(strings.TrimSpace(*req.Status))
		if s != "active" && s != "disabled" {
			return errors.New("无效的 API Key 状态")
		}
		payload["status"] = s
	}
	if len(payload) == 0 {
		return errors.New("未指定要修改的字段")
	}
	_, err := sub2APIDoJSON(
		http.MethodPut,
		fmt.Sprintf("%s/api/v1/keys/%d", site.BaseURL, req.ID),
		auth,
		payload,
		nil,
		"无法更新 API Key，请重试",
	)
	return err
}

func (sub2APIAdapter) DeleteKey(site RelaySite, auth RelayAuth, id uint64) error {
	_, err := sub2APIDoJSON(
		http.MethodDelete,
		fmt.Sprintf("%s/api/v1/keys/%d", site.BaseURL, id),
		auth,
		nil,
		nil,
		"无法删除 API Key，请重试",
	)
	return err
}

func (sub2APIAdapter) Checkin(RelaySite, RelayAuth) (*RelayCheckinStatus, error) {
	return nil, errors.New("Sub2API 面板暂不支持每日签到")
}

func (sub2APIAdapter) ProviderConfig(site RelaySite, auth RelayAuth, key, name, _, platform, model string) provider.Provider {
	p := provider.Provider{
		Name:     name,
		Key:      key,
		Models:   []string{model},
		IconFrom: site.BaseURL,
	}
	applyProviderProtocolURLs(&p, site.BaseURL, platform)
	if tok := strings.TrimSpace(auth.Token); tok != "" {
		p.BalanceURL = site.BaseURL + "/api/v1/user/profile"
		p.BalanceToken = tok
	} else if ck := strings.TrimSpace(auth.Cookies); ck != "" {
		p.BalanceURL = site.BaseURL + "/api/v1/user/profile"
		p.Headers = map[string]string{"Cookie": ck}
	}
	return p
}

func applyProviderProtocolURLs(p *provider.Provider, baseURL, platform string) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "anthropic":
		p.Anthropic = baseURL
		p.Icon = "anthropic"
	case "gemini":
		p.Gemini = baseURL + "/v1beta"
		p.Icon = "gemini"
	case "openai":
		p.Chat = baseURL + "/v1"
		p.Responses = baseURL + "/v1"
		p.Icon = "openai"
	default:
		p.Chat = baseURL + "/v1"
	}
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		}
	}
	return ""
}

func firstIDString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			if t := strings.TrimSpace(v); t != "" {
				return t
			}
		case float64:
			if v > 0 {
				return fmt.Sprintf("%.0f", v)
			}
		case int64:
			if v > 0 {
				return fmt.Sprintf("%d", v)
			}
		}
	}
	return ""
}

func firstAny(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}

func firstFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok {
			return v, true
		}
	}
	return 0, false
}

func firstUint64(m map[string]any, keys ...string) (uint64, bool) {
	for _, k := range keys {
		switch v := m[k].(type) {
		case float64:
			if v >= 0 {
				return uint64(v), true
			}
		case int64:
			if v >= 0 {
				return uint64(v), true
			}
		}
	}
	return 0, false
}
