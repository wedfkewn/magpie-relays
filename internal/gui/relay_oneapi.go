package gui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

type oneAPISpec struct {
	userHeader       string
	fallbackHeader   string
	supportsCheckin  bool
	supportsReveal   bool
	prefersOneHubAPI bool
}

func specForOneAPI(kind RelayKind) oneAPISpec {
	switch kind {
	case RelayKindVeloera:
		return oneAPISpec{
			userHeader:      "Veloera-User",
			fallbackHeader:  defaultOneAPIHeaderName,
			supportsCheckin: true,
			supportsReveal:  true,
		}
	case RelayKindNewAPI:
		return oneAPISpec{
			userHeader:      defaultOneAPIHeaderName,
			supportsCheckin: true,
			supportsReveal:  true,
		}
	case RelayKindOneHub, RelayKindDoneHub:
		return oneAPISpec{
			userHeader:       defaultOneAPIHeaderName,
			supportsCheckin:  false,
			supportsReveal:   false,
			prefersOneHubAPI: true,
		}
	default: // one-api
		return oneAPISpec{
			userHeader:      defaultOneAPIHeaderName,
			supportsCheckin: false,
			supportsReveal:  false,
		}
	}
}

type oneAPIEnvelope struct {
	Success *bool           `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (a oneAPIAdapter) headerName(site RelaySite) string {
	if h := strings.TrimSpace(site.AuthHeader); h != "" {
		return h
	}
	return specForOneAPI(a.kind).userHeader
}

func (a oneAPIAdapter) effectiveUserID(site RelaySite, auth RelayAuth) string {
	if id := strings.TrimSpace(auth.UserID); id != "" {
		return id
	}
	return strings.TrimSpace(site.AuthUserID)
}

func (a oneAPIAdapter) doJSON(method, targetURL string, site RelaySite, auth RelayAuth, body any, failMsg string) (json.RawMessage, error) {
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
	req.Header.Set("Accept", "application/json")
	applyRelayAuthHeaders(req, auth, a.headerName(site), a.effectiveUserID(site, auth))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := relayHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s（%v）", failMsg, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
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
	var env oneAPIEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, errors.New(failMsg)
	}
	if env.Success != nil && !*env.Success {
		if msg := strings.TrimSpace(env.Message); msg != "" {
			if strings.Contains(strings.ToLower(msg), "unauthoriz") || strings.Contains(msg, "未登录") || strings.Contains(msg, "无权") {
				return nil, errRelayUnauthorized
			}
			return nil, errors.New(msg)
		}
		return nil, errors.New(failMsg)
	}
	return env.Data, nil
}

func normalizeSKKey(raw string) string {
	k := strings.TrimSpace(raw)
	if k == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(k), "sk-") {
		return k
	}
	return "sk-" + k
}

func inferModelPlatform(model string) string {
	low := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(low, "claude"):
		return "anthropic"
	case strings.Contains(low, "gemini"):
		return "gemini"
	default:
		return "openai"
	}
}

func roundQuota(raw float64, unit int64) float64 {
	if unit <= 0 {
		unit = defaultRelayQuotaUnit
	}
	return math.Round((raw/float64(unit))*10000) / 10000
}

type oneAPIAdapter struct {
	kind RelayKind
}

func (a oneAPIAdapter) FetchProfile(site RelaySite, auth RelayAuth) (*RelayProfile, error) {
	data, err := a.doJSON(http.MethodGet, site.BaseURL+"/api/user/self", site, auth, nil, "读取账号信息失败")
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errors.New("解析账号信息失败")
	}
	unit := site.QuotaPerUnit
	if unit <= 0 {
		unit = defaultRelayQuotaUnit
	}
	p := &RelayProfile{
		Username:  firstString(raw, "display_name", "username"),
		UserID:    firstIDString(raw, "id", "user_id"),
		Email:     firstString(raw, "email"),
		Group:     firstString(raw, "group"),
		CreatedAt: firstString(raw, "created_at"),
	}
	if q, ok := firstFloat(raw, "quota"); ok {
		bal := roundQuota(q, unit)
		p.Balance = &bal
	}
	if used, ok := firstFloat(raw, "used_quota"); ok {
		u := roundQuota(used, unit)
		p.UsedQuota = &u
	}
	// Check today's check-in state when the panel supports it.
	if specForOneAPI(a.kind).supportsCheckin || site.CheckinSupported {
		if st, cerr := a.getCheckinStatus(site, auth); cerr == nil && st != nil {
			p.Checkin = st
		}
	}
	return p, nil
}

func (a oneAPIAdapter) getCheckinStatus(site RelaySite, auth RelayAuth) (*RelayCheckinStatus, error) {
	data, err := a.doJSON(http.MethodGet, site.BaseURL+"/api/user/checkin", site, auth, nil, "读取签到状态失败")
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return &RelayCheckinStatus{Supported: true}, nil
	}
	st := &RelayCheckinStatus{Supported: true}
	if enabled, ok := raw["enabled"].(bool); ok && !enabled {
		st.Supported = false
		return st, nil
	}
	if checked, ok := raw["checked_in_today"].(bool); ok {
		st.CheckedIn = checked
	} else if stats, ok := raw["stats"].(map[string]any); ok {
		if checked, cok := stats["checked_in_today"].(bool); cok {
			st.CheckedIn = checked
		}
	}
	return st, nil
}

func (a oneAPIAdapter) Checkin(site RelaySite, auth RelayAuth) (*RelayCheckinStatus, error) {
	spec := specForOneAPI(a.kind)
	if !spec.supportsCheckin && !site.CheckinSupported {
		return nil, errors.New("该面板暂不支持签到")
	}
	data, err := a.doJSON(http.MethodPost, site.BaseURL+"/api/user/checkin", site, auth, map[string]any{}, "签到失败")
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "已签到") || strings.Contains(strings.ToLower(msg), "already") {
			return &RelayCheckinStatus{Supported: true, CheckedIn: true, Message: msg}, nil
		}
		return nil, err
	}
	st := &RelayCheckinStatus{Supported: true, CheckedIn: true, Message: "签到成功"}
	var raw map[string]any
	if len(bytes.TrimSpace(data)) > 0 && json.Unmarshal(data, &raw) == nil {
		if q, ok := firstFloat(raw, "quota_awarded", "quota", "reward"); ok && q > 0 {
			val := roundQuota(q, site.QuotaPerUnit)
			st.Quota = &val
			st.Message = fmt.Sprintf("签到成功，获得 $%.4f", val)
		}
	}
	return st, nil
}

func parseOneAPITokenItems(data json.RawMessage) ([]map[string]any, int) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, 0
	}
	var arr []map[string]any
	if json.Unmarshal(data, &arr) == nil {
		return arr, len(arr)
	}
	var obj struct {
		Items []map[string]any `json:"items"`
		Data  []map[string]any `json:"data"`
		Total int              `json:"total"`
	}
	if json.Unmarshal(data, &obj) == nil {
		items := obj.Items
		if len(items) == 0 && len(obj.Data) > 0 {
			items = obj.Data
		}
		return items, obj.Total
	}
	return nil, 0
}

func oneAPIStatusText(raw any) string {
	switch v := raw.(type) {
	case float64:
		switch int(v) {
		case 1:
			return "active"
		case 2:
			return "disabled"
		case 3:
			return "expired"
		case 4:
			return "exhausted"
		default:
			return fmt.Sprintf("status:%d", int(v))
		}
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func (a oneAPIAdapter) ListKeys(site RelaySite, auth RelayAuth) ([]RelayAPIKey, error) {
	unit := site.QuotaPerUnit
	if unit <= 0 {
		unit = defaultRelayQuotaUnit
	}
	const pageSize = 100
	seenIDs := make(map[uint64]bool)
	out := make([]RelayAPIKey, 0)

	fetchPage := func(page int) ([]map[string]any, int, error) {
		urlStr := fmt.Sprintf("%s/api/token/?p=%d&size=%d", site.BaseURL, page, pageSize)
		data, err := a.doJSON(http.MethodGet, urlStr, site, auth, nil, "无法读取 API Key，请重试")
		if err != nil {
			return nil, 0, err
		}
		items, total := parseOneAPITokenItems(data)
		return items, total, nil
	}

	for page := 0; page < 10; page++ {
		items, total, err := fetchPage(page)
		if err != nil {
			return nil, err
		}
		// Some older One API forks are 1-indexed (p=0 returns empty while total > 0).
		if page == 0 && len(items) == 0 && total > 0 {
			continue
		}
		if len(items) == 0 {
			break
		}
		added := 0
		for _, item := range items {
			rawKey := firstString(item, "key", "api_key", "token")
			keyVal := normalizeSKKey(rawKey)
			if keyVal == "" {
				continue
			}
			var idPtr *uint64
			if id, ok := firstUint64(item, "id"); ok {
				if seenIDs[id] {
					continue
				}
				seenIDs[id] = true
				idVal := id
				idPtr = &idVal
			}
			k := RelayAPIKey{
				ID:        idPtr,
				Name:      firstString(item, "name"),
				Key:       keyVal,
				Masked:    strings.Contains(keyVal, "*"),
				GroupName: firstString(item, "group"),
				Status:    oneAPIStatusText(item["status"]),
			}
			if unlim, ok := item["unlimited_quota"].(bool); ok {
				k.UnlimitedQuota = &unlim
			}
			if rem, ok := firstFloat(item, "remain_quota"); ok {
				val := roundQuota(rem, unit)
				k.RemainQuota = &val
			}
			if used, ok := firstFloat(item, "used_quota"); ok {
				val := roundQuota(used, unit)
				k.UsedQuota = &val
			}
			if exp, ok := item["expired_time"].(float64); ok {
				e := int64(exp)
				k.ExpiredTime = &e
			}
			if ts, ok := item["created_time"].(float64); ok && ts > 0 {
				k.CreatedAt = time.Unix(int64(ts), 0).Format(time.RFC3339)
			}
			out = append(out, k)
			added++
		}
		// If a 1-indexed fork returned identical items on p=1 after p=0, added == 0 breaks cleanly.
		if added == 0 || (total > 0 && len(out) >= total) || len(items) < pageSize {
			break
		}
	}
	return out, nil
}

func (a oneAPIAdapter) RevealKey(site RelaySite, auth RelayAuth, id uint64) (string, error) {
	// New API v1.x / Veloera explicit plaintext reveal endpoint.
	if specForOneAPI(a.kind).supportsReveal {
		if data, err := a.doJSON(http.MethodPost, fmt.Sprintf("%s/api/token/%d/key", site.BaseURL, id), site, auth, map[string]any{}, "无法读取完整 API Key"); err == nil && len(bytes.TrimSpace(data)) > 0 {
			var obj map[string]any
			if json.Unmarshal(data, &obj) == nil {
				if key := normalizeSKKey(firstString(obj, "key", "api_key")); key != "" && !strings.Contains(key, "*") {
					return key, nil
				}
			}
			var s string
			if json.Unmarshal(data, &s) == nil {
				if key := normalizeSKKey(s); key != "" && !strings.Contains(key, "*") {
					return key, nil
				}
			}
		} else if errors.Is(err, errRelayUnauthorized) {
			return "", err
		}
	}

	// Fallback: GET /api/token/:id (One API / older New API / One Hub / Done Hub).
	data, err := a.doJSON(http.MethodGet, fmt.Sprintf("%s/api/token/%d", site.BaseURL, id), site, auth, nil, "无法读取完整 API Key")
	if err != nil {
		return "", err
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return "", errors.New("无法解析 API Key 详情")
	}
	key := normalizeSKKey(firstString(obj, "key", "api_key"))
	if key == "" || strings.Contains(key, "*") {
		return "", errors.New("站点返回了脱敏 Key，请到网页端手动复制")
	}
	return key, nil
}

func (a oneAPIAdapter) CreateKey(site RelaySite, auth RelayAuth, req RelayCreateKeyReq) (string, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		if strings.TrimSpace(req.Model) != "" {
			name = site.Name + " " + strings.TrimSpace(req.Model)
		} else {
			name = site.Name + " Key"
		}
	}
	payload := map[string]any{
		"name":            name,
		"remain_quota":    0,
		"expired_time":    -1,
		"unlimited_quota": true,
	}
	if gk := strings.TrimSpace(req.GroupKey); gk != "" && gk != "default" {
		payload["group"] = gk
	}
	before, _ := a.ListKeys(site, auth)
	beforeIDs := make(map[uint64]bool, len(before))
	for _, k := range before {
		if k.ID != nil {
			beforeIDs[*k.ID] = true
		}
	}

	data, err := a.doJSON(http.MethodPost, site.BaseURL+"/api/token/", site, auth, payload, "无法创建 API Key，请重试")
	if err != nil {
		return "", err
	}
	// Some New API / One Hub forks return the created token object directly.
	if len(bytes.TrimSpace(data)) > 0 {
		var obj map[string]any
		if json.Unmarshal(data, &obj) == nil {
			if key := normalizeSKKey(firstString(obj, "key", "api_key")); key != "" && !strings.Contains(key, "*") {
				return key, nil
			}
			if id, ok := firstUint64(obj, "id"); ok {
				if key, rerr := a.RevealKey(site, auth, id); rerr == nil && key != "" {
					return key, nil
				}
			}
		}
	}
	// Vanilla New API / One API POST /api/token/ returns data: null — find the newly created token.
	after, err := a.ListKeys(site, auth)
	if err != nil {
		return "", err
	}
	for _, k := range after {
		if k.ID != nil && !beforeIDs[*k.ID] {
			if !k.Masked && k.Key != "" {
				return k.Key, nil
			}
			return a.RevealKey(site, auth, *k.ID)
		}
	}
	for _, k := range after {
		if k.ID != nil && beforeIDs[*k.ID] {
			continue
		}
		if k.Name == name {
			if !k.Masked && k.Key != "" {
				return k.Key, nil
			}
			if k.ID != nil {
				return a.RevealKey(site, auth, *k.ID)
			}
		}
	}
	return "", errors.New("创建成功但未能自动取回明文 Key，请点击「读取 API Key」刷新")
}

func (a oneAPIAdapter) RenameKey(site RelaySite, auth RelayAuth, id uint64, name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return errors.New("API Key 名称不能为空")
	}
	return a.UpdateKey(site, auth, RelayUpdateKeyReq{ID: id, Name: &trimmed})
}

func (a oneAPIAdapter) UpdateKey(site RelaySite, auth RelayAuth, req RelayUpdateKeyReq) error {
	// Fetch current token object first so PUT /api/token/ never zeroes quota, expiry, or model limits.
	data, err := a.doJSON(http.MethodGet, fmt.Sprintf("%s/api/token/%d", site.BaseURL, req.ID), site, auth, nil, "读取原 API Key 信息失败")
	if err != nil {
		return err
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		return errors.New("解析原 API Key 信息失败")
	}
	obj["id"] = req.ID
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return errors.New("API Key 名称不能为空")
		}
		obj["name"] = name
	}
	if req.Status != nil {
		switch strings.ToLower(strings.TrimSpace(*req.Status)) {
		case "active", "enabled", "1":
			obj["status"] = 1
		case "disabled", "2":
			obj["status"] = 2
		default:
			return errors.New("无效的 API Key 状态")
		}
	}
	if req.UnlimitedQuota != nil {
		obj["unlimited_quota"] = *req.UnlimitedQuota
		if *req.UnlimitedQuota && req.RemainQuotaUSD == nil {
			obj["remain_quota"] = 0
		}
	}
	if req.RemainQuotaUSD != nil {
		if *req.RemainQuotaUSD < 0 {
			return errors.New("额度不能为负数")
		}
		unit := site.QuotaPerUnit
		if unit <= 0 {
			unit = defaultRelayQuotaUnit
		}
		obj["remain_quota"] = int64(math.Round(*req.RemainQuotaUSD * float64(unit)))
		if req.UnlimitedQuota == nil {
			obj["unlimited_quota"] = false
		}
	}
	if req.ExpiredTime != nil {
		obj["expired_time"] = *req.ExpiredTime
	}
	_, err = a.doJSON(http.MethodPut, site.BaseURL+"/api/token/", site, auth, obj, "无法更新 API Key，请重试")
	return err
}

func (a oneAPIAdapter) DeleteKey(site RelaySite, auth RelayAuth, id uint64) error {
	_, err := a.doJSON(http.MethodDelete, fmt.Sprintf("%s/api/token/%d", site.BaseURL, id), site, auth, nil, "无法删除 API Key，请重试")
	return err
}

func (a oneAPIAdapter) FetchCatalog(site RelaySite, auth RelayAuth) ([]RelayCatalogGroup, error) {
	spec := specForOneAPI(a.kind)

	// One Hub / Done Hub catalog: /api/available_model or /api/prices
	if spec.prefersOneHubAPI {
		if groups := a.fetchOneHubCatalog(site, auth); len(groups) > 0 {
			return groups, nil
		}
	}

	// New API / Veloera catalog: /api/pricing + /api/user/self/groups
	if groups := a.fetchNewAPICatalog(site, auth); len(groups) > 0 {
		return groups, nil
	}

	// Fallback: /api/user/models or /api/user/available_models
	for _, ep := range []string{"/api/user/models", "/api/user/available_models"} {
		data, err := a.doJSON(http.MethodGet, site.BaseURL+ep, site, auth, nil, "无法读取模型目录")
		if err != nil {
			if errors.Is(err, errRelayUnauthorized) {
				return nil, err
			}
			continue
		}
		var names []string
		if json.Unmarshal(data, &names) == nil && len(names) > 0 {
			return bucketModelsByPlatform("default", "默认分组", names), nil
		}
	}
	return nil, errors.New("无法读取该站点的模型目录，请重试")
}

func (a oneAPIAdapter) fetchUserGroups(site RelaySite, auth RelayAuth) (map[string]struct {
	ratio *float64
	desc  string
}, bool) {
	data, err := a.doJSON(http.MethodGet, site.BaseURL+"/api/user/self/groups", site, auth, nil, "读取可用分组失败")
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return nil, false
	}
	var raw map[string]struct {
		Desc  string   `json:"desc"`
		Ratio *float64 `json:"ratio"`
	}
	if json.Unmarshal(data, &raw) != nil || len(raw) == 0 {
		return nil, false
	}
	out := make(map[string]struct {
		ratio *float64
		desc  string
	}, len(raw))
	for k, v := range raw {
		gk := strings.TrimSpace(k)
		if gk == "" {
			continue
		}
		out[gk] = struct {
			ratio *float64
			desc  string
		}{ratio: v.Ratio, desc: strings.TrimSpace(v.Desc)}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func (a oneAPIAdapter) fetchNewAPICatalog(site RelaySite, auth RelayAuth) []RelayCatalogGroup {
	req, err := http.NewRequest(http.MethodGet, site.BaseURL+"/api/pricing", nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")
	applyRelayAuthHeaders(req, auth, a.headerName(site), a.effectiveUserID(site, auth))
	resp, err := relayHTTPClient.Do(req)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp != nil {
			resp.Body.Close()
		}
		return nil
	}
	rawBody, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	resp.Body.Close()
	if err != nil || len(bytes.TrimSpace(rawBody)) == 0 {
		return nil
	}
	var env struct {
		Success    *bool              `json:"success"`
		GroupRatio map[string]float64 `json:"group_ratio"`
		Data       []struct {
			ModelName              string   `json:"model_name"`
			EnableGroups           []string `json:"enable_groups"`
			SupportedEndpointTypes []string `json:"supported_endpoint_types"`
			QuotaType              *int     `json:"quota_type"`
			ModelRatio             *float64 `json:"model_ratio"`
			CompletionRatio        *float64 `json:"completion_ratio"`
			ModelPrice             *float64 `json:"model_price"`
		} `json:"data"`
	}
	if json.Unmarshal(rawBody, &env) != nil || (env.Success != nil && !*env.Success) || len(env.Data) == 0 {
		return nil
	}
	allowedGroups, hasAllowed := a.fetchUserGroups(site, auth)

	groupOrder := make([]string, 0)
	groupModels := make(map[string]map[string]RelayCatalogModel)
	for _, m := range env.Data {
		name := strings.TrimSpace(m.ModelName)
		if name == "" {
			continue
		}
		pf := inferModelPlatform(name)
		for _, ep := range m.SupportedEndpointTypes {
			switch strings.ToLower(ep) {
			case "anthropic":
				pf = "anthropic"
			case "gemini":
				pf = "gemini"
			}
		}
		grps := m.EnableGroups
		if len(grps) == 0 {
			grps = []string{"default"}
		}
		cm := RelayCatalogModel{
			Name:            name,
			Platform:        pf,
			QuotaType:       m.QuotaType,
			ModelRatio:      m.ModelRatio,
			CompletionRatio: m.CompletionRatio,
			ModelPrice:      m.ModelPrice,
		}
		for _, g := range grps {
			g = strings.TrimSpace(g)
			if g == "" {
				continue
			}
			if hasAllowed {
				if _, ok := allowedGroups[g]; !ok {
					continue
				}
			}
			if _, exists := groupModels[g]; !exists {
				groupModels[g] = make(map[string]RelayCatalogModel)
				groupOrder = append(groupOrder, g)
			}
			groupModels[g][name] = cm
		}
	}
	// If the account's allowed list filtered everything out unexpectedly, don't return empty.
	if len(groupOrder) == 0 && hasAllowed {
		for _, m := range env.Data {
			name := strings.TrimSpace(m.ModelName)
			if name == "" {
				continue
			}
			pf := inferModelPlatform(name)
			for _, ep := range m.SupportedEndpointTypes {
				switch strings.ToLower(ep) {
				case "anthropic":
					pf = "anthropic"
				case "gemini":
					pf = "gemini"
				}
			}
			grps := m.EnableGroups
			if len(grps) == 0 {
				grps = []string{"default"}
			}
			cm := RelayCatalogModel{
				Name:            name,
				Platform:        pf,
				QuotaType:       m.QuotaType,
				ModelRatio:      m.ModelRatio,
				CompletionRatio: m.CompletionRatio,
				ModelPrice:      m.ModelPrice,
			}
			for _, g := range grps {
				g = strings.TrimSpace(g)
				if g == "" {
					continue
				}
				if _, exists := groupModels[g]; !exists {
					groupModels[g] = make(map[string]RelayCatalogModel)
					groupOrder = append(groupOrder, g)
				}
				groupModels[g][name] = cm
			}
		}
	}
	sort.Strings(groupOrder)

	out := make([]RelayCatalogGroup, 0)
	var nextID uint64 = 1
	for _, gName := range groupOrder {
		var ratioPtr *float64
		var desc string
		if hasAllowed {
			if info, ok := allowedGroups[gName]; ok {
				ratioPtr = info.ratio
				desc = info.desc
			}
		}
		if ratioPtr == nil && env.GroupRatio != nil {
			if r, ok := env.GroupRatio[gName]; ok {
				rv := r
				ratioPtr = &rv
			}
		}
		byPF := make(map[string][]RelayCatalogModel)
		for _, m := range groupModels[gName] {
			byPF[m.Platform] = append(byPF[m.Platform], m)
		}
		pfs := make([]string, 0, len(byPF))
		for pf := range byPF {
			pfs = append(pfs, pf)
		}
		sort.Strings(pfs)
		for _, pf := range pfs {
			ms := byPF[pf]
			sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
			displayName := gName
			if len(pfs) > 1 {
				displayName = gName + " (" + pf + ")"
			}
			out = append(out, RelayCatalogGroup{
				ID:          nextID,
				Key:         gName,
				Name:        displayName,
				Platform:    pf,
				Ratio:       ratioPtr,
				Description: desc,
				Models:      ms,
			})
			nextID++
		}
	}
	return out
}

func (a oneAPIAdapter) fetchOneHubCatalog(site RelaySite, auth RelayAuth) []RelayCatalogGroup {
	data, err := a.doJSON(http.MethodGet, site.BaseURL+"/api/available_model", site, auth, nil, "读取模型失败")
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	var m map[string]struct {
		Groups []string `json:"groups"`
	}
	if json.Unmarshal(data, &m) != nil || len(m) == 0 {
		return nil
	}
	groupOrder := make([]string, 0)
	groupModels := make(map[string]map[string]RelayCatalogModel)
	for rawName, meta := range m {
		name := strings.TrimSpace(rawName)
		if name == "" {
			continue
		}
		pf := inferModelPlatform(name)
		grps := meta.Groups
		if len(grps) == 0 {
			grps = []string{"default"}
		}
		for _, g := range grps {
			g = strings.TrimSpace(g)
			if g == "" {
				continue
			}
			if _, ok := groupModels[g]; !ok {
				groupModels[g] = make(map[string]RelayCatalogModel)
				groupOrder = append(groupOrder, g)
			}
			groupModels[g][name] = RelayCatalogModel{Name: name, Platform: pf}
		}
	}
	sort.Strings(groupOrder)
	out := make([]RelayCatalogGroup, 0)
	var nextID uint64 = 1
	for _, gName := range groupOrder {
		byPF := make(map[string][]RelayCatalogModel)
		for _, cm := range groupModels[gName] {
			byPF[cm.Platform] = append(byPF[cm.Platform], cm)
		}
		pfs := make([]string, 0, len(byPF))
		for pf := range byPF {
			pfs = append(pfs, pf)
		}
		sort.Strings(pfs)
		for _, pf := range pfs {
			ms := byPF[pf]
			sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
			displayName := gName
			if gName == "default" {
				displayName = "默认分组"
			}
			if len(pfs) > 1 {
				displayName += " (" + pf + ")"
			}
			out = append(out, RelayCatalogGroup{
				ID:       nextID,
				Key:      gName,
				Name:     displayName,
				Platform: pf,
				Models:   ms,
			})
			nextID++
		}
	}
	return out
}

func bucketModelsByPlatform(groupKey, groupLabel string, modelNames []string) []RelayCatalogGroup {
	byPF := make(map[string][]RelayCatalogModel)
	seen := make(map[string]bool)
	for _, raw := range modelNames {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		pf := inferModelPlatform(name)
		byPF[pf] = append(byPF[pf], RelayCatalogModel{Name: name, Platform: pf})
	}
	pfs := make([]string, 0, len(byPF))
	for pf := range byPF {
		pfs = append(pfs, pf)
	}
	sort.Strings(pfs)
	out := make([]RelayCatalogGroup, 0, len(pfs))
	var nextID uint64 = 1
	for _, pf := range pfs {
		ms := byPF[pf]
		sort.Slice(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
		out = append(out, RelayCatalogGroup{
			ID:       nextID,
			Key:      groupKey,
			Name:     groupLabel,
			Platform: pf,
			Models:   ms,
		})
		nextID++
	}
	return out
}

func (a oneAPIAdapter) ProviderConfig(site RelaySite, auth RelayAuth, key, name, _, platform, model string) provider.Provider {
	unit := site.QuotaPerUnit
	if unit <= 0 {
		unit = defaultRelayQuotaUnit
	}
	p := provider.Provider{
		Name:     name,
		Key:      normalizeSKKey(key),
		Models:   []string{model},
		IconFrom: site.BaseURL,
	}
	applyProviderProtocolURLs(&p, site.BaseURL, platform)
	if tok := strings.TrimSpace(auth.Token); tok != "" {
		p.BalanceURL = site.BaseURL + "/api/user/self"
		p.BalancePath = "$data.quota / " + strconv.FormatInt(unit, 10)
		p.BalanceToken = tok
	} else if ck := strings.TrimSpace(auth.Cookies); ck != "" {
		p.BalanceURL = site.BaseURL + "/api/user/self"
		p.BalancePath = "$data.quota / " + strconv.FormatInt(unit, 10)
		if p.Headers == nil {
			p.Headers = make(map[string]string)
		}
		p.Headers["Cookie"] = ck
	}
	if uid := a.effectiveUserID(site, auth); uid != "" {
		if p.Headers == nil {
			p.Headers = make(map[string]string)
		}
		p.Headers[a.headerName(site)] = uid
	}
	return p
}
