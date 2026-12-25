package gui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/provider"
)

const (
	relaySitesFile         = "relay_sites.json"
	relayAuthFile          = "relay_auth.json"
	relayRecordsFile       = "relay_records.json"
	relayHiddenRecordsFile = "relay_hidden_records.json"
)

var relayStoreMu sync.Mutex

func relaySitesPath() string         { return filepath.Join(appdir.Config(), relaySitesFile) }
func relayAuthPath() string          { return filepath.Join(appdir.Config(), relayAuthFile) }
func relayRecordsPath() string       { return filepath.Join(appdir.Config(), relayRecordsFile) }
func relayHiddenRecordsPath() string { return filepath.Join(appdir.Config(), relayHiddenRecordsFile) }

func writeRelayFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".relay-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

func normalizeRelayBaseURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("站点地址不能为空")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", errors.New("站点地址格式无效")
	}
	if !strings.EqualFold(u.Scheme, "https") && !strings.EqualFold(u.Scheme, "http") {
		return "", errors.New("仅支持 http/https 站点地址")
	}
	if u.User != nil {
		return "", errors.New("站点地址不能包含账号密码")
	}
	base := strings.ToLower(u.Scheme) + "://" + u.Host
	return strings.TrimRight(base, "/"), nil
}

func defaultRechargeURLFor(kind RelayKind, baseURL string) string {
	switch kind {
	case RelayKindSub2API:
		return baseURL + "/purchase"
	case RelayKindNewAPI, RelayKindVeloera:
		return baseURL + "/console/topup"
	case RelayKindOneAPI, RelayKindOneHub, RelayKindDoneHub:
		return baseURL + "/topup"
	default:
		return baseURL
	}
}

func fillSiteDefaults(s *RelaySite) {
	if s.Kind == "" {
		s.Kind = RelayKindUnknown
	}
	s.KindLabel = relayKindLabel(s.Kind)
	if s.QuotaPerUnit <= 0 {
		s.QuotaPerUnit = defaultRelayQuotaUnit
	}
	if strings.TrimSpace(s.RechargeURL) == "" && s.BaseURL != "" {
		s.RechargeURL = defaultRechargeURLFor(s.Kind, s.BaseURL)
	}
	if s.AuthHeader == "" && isOneAPIFamily(s.Kind) {
		switch s.Kind {
		case RelayKindVeloera:
			s.AuthHeader = "Veloera-User"
		case RelayKindNewAPI:
			s.AuthHeader = defaultOneAPIHeaderName
		}
	}
}

func loadRelaySitesLocked() []RelaySite {
	b, err := os.ReadFile(relaySitesPath())
	if err != nil {
		return nil
	}
	var sites []RelaySite
	if json.Unmarshal(b, &sites) != nil {
		return nil
	}
	for i := range sites {
		fillSiteDefaults(&sites[i])
	}
	return sites
}

func loadRelayAuthMapLocked() map[string]RelayAuth {
	out := make(map[string]RelayAuth)
	b, err := os.ReadFile(relayAuthPath())
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func saveRelaySitesLocked(sites []RelaySite) error {
	for i := range sites {
		fillSiteDefaults(&sites[i])
	}
	b, err := json.MarshalIndent(sites, "", "  ")
	if err != nil {
		return err
	}
	return writeRelayFileAtomic(relaySitesPath(), append(b, '\n'), 0o600)
}

func saveRelayAuthMapLocked(m map[string]RelayAuth) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeRelayFileAtomic(relayAuthPath(), append(b, '\n'), 0o600)
}

func listRelaySites() []RelaySite {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	sites := loadRelaySitesLocked()
	auths := loadRelayAuthMapLocked()
	out := make([]RelaySite, 0, len(sites))
	for _, s := range sites {
		fillSiteDefaults(&s)
		if a, ok := auths[s.ID]; ok {
			s.LoggedIn = a.hasCred()
			s.AuthMode = a.mode()
			if s.AuthUserID == "" && a.UserID != "" {
				s.AuthUserID = a.UserID
			}
		}
		out = append(out, s)
	}
	return out
}

func getRelaySite(siteID string) (RelaySite, error) {
	siteID = strings.TrimSpace(siteID)
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	sites := loadRelaySitesLocked()
	if siteID == "" && len(sites) > 0 {
		s := sites[0]
		fillSiteDefaults(&s)
		return s, nil
	}
	for _, s := range sites {
		if s.ID == siteID {
			fillSiteDefaults(&s)
			return s, nil
		}
	}
	return RelaySite{}, errors.New("未找到对应的中转站配置")
}

func getRelayAuth(siteID string) RelayAuth {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	return loadRelayAuthMapLocked()[siteID]
}

func saveRelayAuth(siteID string, auth RelayAuth) error {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	m := loadRelayAuthMapLocked()
	auth.Token = strings.TrimSpace(auth.Token)
	auth.Cookies = strings.TrimSpace(auth.Cookies)
	auth.UserID = strings.TrimSpace(auth.UserID)
	if !auth.hasCred() && auth.UserID == "" {
		delete(m, siteID)
	} else {
		m[siteID] = auth
	}
	if err := saveRelayAuthMapLocked(m); err != nil {
		return err
	}
	// Keep site.AuthUserID mirrored for display when userId was captured via login.
	if auth.UserID != "" {
		sites := loadRelaySitesLocked()
		for i := range sites {
			if sites[i].ID == siteID && sites[i].AuthUserID != auth.UserID {
				sites[i].AuthUserID = auth.UserID
				_ = saveRelaySitesLocked(sites)
				break
			}
		}
	}
	return nil
}

func clearRelayAuth(siteID string) error {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	m := loadRelayAuthMapLocked()
	delete(m, siteID)
	return saveRelayAuthMapLocked(m)
}

func saveRelaySite(in RelaySite) (RelaySite, error) {
	base, err := normalizeRelayBaseURL(in.BaseURL)
	if err != nil {
		return RelaySite{}, err
	}
	kind := normalizeRelayKind(string(in.Kind))
	if kind == RelayKindUnknown {
		return RelaySite{}, errors.New("请选择面板类型")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		if u, uerr := url.Parse(base); uerr == nil {
			name = u.Hostname()
		} else {
			name = base
		}
	}

	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	sites := loadRelaySitesLocked()

	if in.ID == "" {
		var rb [6]byte
		_, _ = rand.Read(rb[:])
		in.ID = "relay-" + hex.EncodeToString(rb[:])
		in.CreatedAt = time.Now().UnixMilli()
	}

	in.Name = name
	in.BaseURL = base
	in.Kind = kind
	in.AuthUserID = strings.TrimSpace(in.AuthUserID)
	in.AuthHeader = strings.TrimSpace(in.AuthHeader)
	in.RechargeURL = strings.TrimSpace(in.RechargeURL)
	fillSiteDefaults(&in)

	replaced := false
	for i := range sites {
		if sites[i].ID == in.ID {
			in.CreatedAt = sites[i].CreatedAt
			if in.DetectedBy == "" {
				in.DetectedBy = sites[i].DetectedBy
			}
			sites[i] = in
			replaced = true
			break
		}
	}
	if !replaced {
		sites = append(sites, in)
	}
	if err := saveRelaySitesLocked(sites); err != nil {
		return RelaySite{}, err
	}
	return in, nil
}

func deleteRelaySite(siteID string) error {
	siteID = strings.TrimSpace(siteID)
	if siteID == "" {
		return errors.New("站点 ID 不能为空")
	}
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	sites := loadRelaySitesLocked()
	filtered := make([]RelaySite, 0, len(sites))
	removed := false
	for _, s := range sites {
		if s.ID == siteID {
			removed = true
			continue
		}
		filtered = append(filtered, s)
	}
	if !removed {
		return errors.New("未找到要删除的站点")
	}
	if err := saveRelaySitesLocked(filtered); err != nil {
		return err
	}
	auths := loadRelayAuthMapLocked()
	delete(auths, siteID)
	return saveRelayAuthMapLocked(auths)
}

func loadRelayRecords() ([]RelayAddedRecord, error) {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	b, err := os.ReadFile(relayRecordsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var records []RelayAddedRecord
	if err := json.Unmarshal(b, &records); err != nil {
		return nil, err
	}
	return records, nil
}

func appendRelayRecord(rec RelayAddedRecord) error {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	var records []RelayAddedRecord
	if b, err := os.ReadFile(relayRecordsPath()); err == nil {
		_ = json.Unmarshal(b, &records)
	}
	updated := make([]RelayAddedRecord, 0, len(records)+1)
	updated = append(updated, rec)
	for _, existing := range records {
		if existing.ProviderID == rec.ProviderID && existing.Model == rec.Model {
			continue
		}
		updated = append(updated, existing)
	}
	b, err := json.MarshalIndent(updated, "", "  ")
	if err != nil {
		return err
	}
	return writeRelayFileAtomic(relayRecordsPath(), append(b, '\n'), 0o600)
}

func loadRelayHiddenProviders() map[string]bool {
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	out := make(map[string]bool)
	b, err := os.ReadFile(relayHiddenRecordsPath())
	if err != nil {
		return out
	}
	var ids []string
	if json.Unmarshal(b, &ids) == nil {
		for _, id := range ids {
			if id != "" {
				out[id] = true
			}
		}
	}
	return out
}

func deleteRelayRecord(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("记录 ID 不能为空")
	}
	relayStoreMu.Lock()
	defer relayStoreMu.Unlock()
	if strings.HasPrefix(id, "prov-") {
		pid := strings.TrimPrefix(id, "prov-")
		var ids []string
		if b, err := os.ReadFile(relayHiddenRecordsPath()); err == nil {
			_ = json.Unmarshal(b, &ids)
		}
		found := false
		for _, existing := range ids {
			if existing == pid {
				found = true
				break
			}
		}
		if !found && pid != "" {
			ids = append(ids, pid)
			b, err := json.MarshalIndent(ids, "", "  ")
			if err != nil {
				return err
			}
			return writeRelayFileAtomic(relayHiddenRecordsPath(), append(b, '\n'), 0o600)
		}
		return nil
	}
	var records []RelayAddedRecord
	if b, err := os.ReadFile(relayRecordsPath()); err == nil {
		_ = json.Unmarshal(b, &records)
	}
	filtered := make([]RelayAddedRecord, 0, len(records))
	for _, r := range records {
		if r.ID != id {
			filtered = append(filtered, r)
		}
	}
	b, err := json.MarshalIndent(filtered, "", "  ")
	if err != nil {
		return err
	}
	return writeRelayFileAtomic(relayRecordsPath(), append(b, '\n'), 0o600)
}

func relayActiveAgentsByProvider() map[string][]string {
	activeByProvider := make(map[string][]string)
	for _, a := range agent.All() {
		f := a.Field("model")
		if f == nil || f.Get == nil {
			continue
		}
		if pid, _, ok := strings.Cut(strings.TrimSpace(f.Get()), "/"); ok && pid != "" {
			activeByProvider[pid] = append(activeByProvider[pid], a.ID)
		}
	}
	return activeByProvider
}

func isProviderFromSite(p provider.Provider, baseURL string) bool {
	if baseURL == "" {
		return false
	}
	return strings.HasPrefix(p.IconFrom, baseURL) ||
		strings.HasPrefix(p.Chat, baseURL) ||
		strings.HasPrefix(p.Anthropic, baseURL) ||
		strings.HasPrefix(p.Responses, baseURL) ||
		strings.HasPrefix(p.Gemini, baseURL)
}

func listRelayRecords() []RelayAddedRecord {
	sites := listRelaySites()
	siteByID := make(map[string]RelaySite, len(sites))
	for _, s := range sites {
		siteByID[s.ID] = s
	}
	records, _ := loadRelayRecords()
	providers := provider.All()
	byID := make(map[string]provider.Provider, len(providers))
	for _, p := range providers {
		byID[p.ID] = p
	}
	activeByProvider := relayActiveAgentsByProvider()

	seenProviders := make(map[string]bool)
	out := make([]RelayAddedRecord, 0, len(records)+len(providers))
	for _, r := range records {
		if p, ok := byID[r.ProviderID]; ok {
			r.ProviderName = p.Name
		}
		if s, ok := siteByID[r.SiteID]; ok {
			r.SiteName = s.Name
		}
		r.ActiveAgents = activeByProvider[r.ProviderID]
		seenProviders[r.ProviderID] = true
		out = append(out, r)
	}

	hidden := loadRelayHiddenProviders()
	for _, p := range providers {
		if seenProviders[p.ID] || hidden[p.ID] {
			continue
		}
		var matched *RelaySite
		for i := range sites {
			if isProviderFromSite(p, sites[i].BaseURL) {
				matched = &sites[i]
				break
			}
		}
		if matched == nil {
			continue
		}
		model := ""
		if len(p.Models) > 0 {
			model = p.Models[0]
		}
		out = append(out, RelayAddedRecord{
			ID:           "prov-" + p.ID,
			SiteID:       matched.ID,
			SiteName:     matched.Name,
			ProviderID:   p.ID,
			ProviderName: p.Name,
			Model:        model,
			ActiveAgents: activeByProvider[p.ID],
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out
}

func importRelayKeyToMagpie(site RelaySite, auth RelayAuth, key, name, groupName, platform, model string, agents []string) (string, []string, []string, error) {
	key = strings.TrimSpace(key)
	model = strings.TrimSpace(model)
	name = strings.TrimSpace(name)
	if key == "" {
		return "", nil, nil, errors.New("API Key 不能为空")
	}
	if model == "" {
		return "", nil, nil, errors.New("请选择模型")
	}
	if name == "" {
		if groupName != "" {
			name = site.Name + " " + groupName
		} else {
			name = site.Name + " " + model
		}
	}
	adapter, err := relayAdapterFor(site.Kind)
	if err != nil {
		return "", nil, nil, err
	}
	p := adapter.ProviderConfig(site, auth, key, name, groupName, platform, model)

	providerID, err := provider.Add(p)
	if err != nil {
		for _, existing := range provider.All() {
			if existing.Key == key && existing.Chat == p.Chat && existing.Anthropic == p.Anthropic && existing.Responses == p.Responses && existing.Gemini == p.Gemini {
				providerID = existing.ID
				changed := false
				hasModel := false
				for _, m := range existing.Models {
					if m == model {
						hasModel = true
						break
					}
				}
				if !hasModel {
					existing.Models = append(existing.Models, model)
					changed = true
				}
				// Wire balance settings if the existing provider did not have them yet.
				if existing.BalanceURL == "" && p.BalanceURL != "" {
					existing.BalanceURL = p.BalanceURL
					existing.BalancePath = p.BalancePath
					changed = true
				}
				if existing.BalanceToken == "" && p.BalanceToken != "" {
					existing.BalanceToken = p.BalanceToken
					changed = true
				}
				if len(p.Headers) > 0 {
					if existing.Headers == nil {
						existing.Headers = make(map[string]string, len(p.Headers))
					}
					for hk, hv := range p.Headers {
						if existing.Headers[hk] == "" {
							existing.Headers[hk] = hv
							changed = true
						}
					}
				}
				if changed {
					if saveErr := provider.Save(existing); saveErr != nil {
						return "", nil, nil, saveErr
					}
				}
				err = nil
				break
			}
		}
		if err != nil {
			return "", nil, nil, err
		}
	}

	var applied, errs []string
	val := providerID + "/" + model
	for _, agentID := range agents {
		a, err := agent.Find(agentID)
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", agentID, err))
			continue
		}
		f := a.Field("model")
		if f == nil {
			errs = append(errs, fmt.Sprintf("%s: 不支持模型选择", a.Name))
			continue
		}
		if err := a.Pick(f.Key, val); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", a.Name, err))
			continue
		}
		applied = append(applied, a.ID)
	}

	var rb [8]byte
	_, _ = rand.Read(rb[:])
	_ = appendRelayRecord(RelayAddedRecord{
		ID:           fmt.Sprintf("%x", rb[:]),
		SiteID:       site.ID,
		SiteName:     site.Name,
		ProviderID:   providerID,
		ProviderName: name,
		Model:        model,
		GroupName:    groupName,
		Platform:     platform,
		Agents:       applied,
		CreatedAt:    time.Now().UnixMilli(),
	})

	return providerID, applied, errs, nil
}
