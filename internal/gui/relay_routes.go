package gui

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/yetone/magpie/internal/provider"
)

func failRelay(rw http.ResponseWriter, err error) {
	if errors.Is(err, errRelayUnauthorized) {
		http.Error(rw, err.Error(), http.StatusUnauthorized)
		return
	}
	fail(rw, err)
}

func requireRelaySiteAndAuth(rw http.ResponseWriter, siteID string) (RelaySite, RelayAuth, RelayAdapter, bool) {
	site, err := getRelaySite(siteID)
	if err != nil {
		fail(rw, err)
		return RelaySite{}, RelayAuth{}, nil, false
	}
	auth := getRelayAuth(site.ID)
	if !auth.hasCred() {
		http.Error(rw, "请先登录"+site.Name, http.StatusUnauthorized)
		return RelaySite{}, RelayAuth{}, nil, false
	}
	adapter, err := relayAdapterFor(site.Kind)
	if err != nil {
		fail(rw, err)
		return RelaySite{}, RelayAuth{}, nil, false
	}
	return site, auth, adapter, true
}

func enrichRelayKeysWithProviders(site RelaySite, keys []RelayAPIKey) {
	if len(keys) == 0 {
		return
	}
	activeByProvider := relayActiveAgentsByProvider()
	byKey := make(map[string][]RelayKeyProviderRef)
	for _, p := range provider.All() {
		if !isProviderFromSite(p, site.BaseURL) || strings.TrimSpace(p.Key) == "" {
			continue
		}
		k := strings.TrimSpace(p.Key)
		byKey[k] = append(byKey[k], RelayKeyProviderRef{
			ID:           p.ID,
			Name:         p.Name,
			Models:       append([]string(nil), p.Models...),
			ActiveAgents: activeByProvider[p.ID],
		})
	}
	for i := range keys {
		if keys[i].Masked {
			continue
		}
		if refs := byKey[strings.TrimSpace(keys[i].Key)]; len(refs) > 0 {
			keys[i].Providers = refs
		}
	}
}

func relayRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/relays/sites", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, map[string]any{"sites": listRelaySites()})
	})

	mux.HandleFunc("POST /api/relays/detect", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		res, err := detectRelaySite(in.URL)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, res)
	})

	mux.HandleFunc("POST /api/relays/sites/save", func(rw http.ResponseWriter, r *http.Request) {
		var in RelaySite
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		saved, err := saveRelaySite(in)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"site": saved, "sites": listRelaySites()})
	})

	mux.HandleFunc("POST /api/relays/sites/delete", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID              string `json:"id"`
			RemoveRecords   bool   `json:"removeRecords"`
			RemoveProviders bool   `json:"removeProviders"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if site, err := getRelaySite(in.ID); err == nil {
			closeRelayRechargeWindow(site.ID)
			closeRelayLoginWindowOnly(site.ID)
			clearRelayWebData(w, site)
		}
		delRecs, delProvs, err := deleteRelaySiteOpts(in.ID, in.RemoveRecords, in.RemoveProviders)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{
			"sites":            listRelaySites(),
			"deletedRecords":   delRecs,
			"deletedProviders": delProvs,
		})
	})

	mux.HandleFunc("POST /api/relays/sites/reorder", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := reorderRelaySites(in.IDs); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"sites": listRelaySites()})
	})

	mux.HandleFunc("GET /api/relays/sites/export", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, exportRelaySites())
	})

	mux.HandleFunc("POST /api/relays/sites/import", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Bundle    RelaySiteExportBundle `json:"bundle"`
			Overwrite bool                  `json:"overwrite"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, importRelaySites(in.Bundle, in.Overwrite))
	})

	mux.HandleFunc("POST /api/relays/overview", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ProbeOffline bool `json:"probeOffline"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		writeJSON(rw, fetchRelayOverview(in.ProbeOffline))
	})

	mux.HandleFunc("POST /api/relays/checkin-all", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			OnlyAuto bool `json:"onlyAuto"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		writeJSON(rw, map[string]any{"results": checkinAllRelays(in.OnlyAuto)})
	})

	mux.HandleFunc("GET /api/relays/profile", func(rw http.ResponseWriter, r *http.Request) {
		siteID := r.URL.Query().Get("site")
		site, err := getRelaySite(siteID)
		if err != nil {
			fail(rw, err)
			return
		}
		auth := getRelayAuth(site.ID)
		if !auth.hasCred() {
			writeJSON(rw, map[string]any{"loggedIn": false, "site": site})
			return
		}
		adapter, err := relayAdapterFor(site.Kind)
		if err != nil {
			writeJSON(rw, map[string]any{"loggedIn": false, "error": err.Error()})
			return
		}
		prof, err := adapter.FetchProfile(site, auth)
		if err != nil {
			writeJSON(rw, map[string]any{
				"loggedIn": false,
				"expired":  errors.Is(err, errRelayUnauthorized),
				"error":    err.Error(),
			})
			return
		}
		// Keep site.AuthUserID synced if profile returned a user ID.
		if prof.UserID != "" && auth.UserID == "" {
			auth.UserID = prof.UserID
			_ = saveRelayAuth(site.ID, auth)
		}
		writeJSON(rw, map[string]any{"loggedIn": true, "authMode": auth.mode(), "profile": prof})
	})

	mux.HandleFunc("POST /api/relays/login/token", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
			Token  string `json:"token"`
			UserID string `json:"userId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		parsed, err := parseRelayPasteInput(in.Token, site.AuthHeader, in.UserID)
		if err != nil {
			fail(rw, err)
			return
		}
		adapter, err := relayAdapterFor(site.Kind)
		if err != nil {
			fail(rw, err)
			return
		}
		auth := RelayAuth{
			Token:   parsed.Token,
			Cookies: parsed.Cookies,
			UserID:  parsed.UserID,
		}
		prof, err := adapter.FetchProfile(site, auth)
		if err != nil {
			fail(rw, err)
			return
		}
		if prof.UserID != "" && auth.UserID == "" {
			auth.UserID = prof.UserID
		}
		if err := saveRelayAuth(site.ID, auth); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{
			"loggedIn": true,
			"authMode": auth.mode(),
			"summary":  parsed.Summary,
			"profile":  prof,
		})
	})

	mux.HandleFunc("POST /api/relays/login/paste", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID  string `json:"siteId"`
			Raw     string `json:"raw"`
			UserID  string `json:"userId"`
			Preview bool   `json:"preview"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		parsed, err := parseRelayPasteInput(in.Raw, site.AuthHeader, in.UserID)
		if err != nil {
			fail(rw, err)
			return
		}
		if in.Preview {
			writeJSON(rw, parsed)
			return
		}
		adapter, err := relayAdapterFor(site.Kind)
		if err != nil {
			fail(rw, err)
			return
		}
		auth := RelayAuth{
			Token:   parsed.Token,
			Cookies: parsed.Cookies,
			UserID:  parsed.UserID,
		}
		prof, err := adapter.FetchProfile(site, auth)
		if err != nil {
			fail(rw, err)
			return
		}
		if prof.UserID != "" && auth.UserID == "" {
			auth.UserID = prof.UserID
		}
		if err := saveRelayAuth(site.ID, auth); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{
			"loggedIn": true,
			"authMode": auth.mode(),
			"summary":  parsed.Summary,
			"profile":  prof,
		})
	})

	mux.HandleFunc("POST /api/relays/login/open", func(rw http.ResponseWriter, r *http.Request) {
		if isWeb(w) {
			fail(rw, errors.New("网页模式暂不支持弹窗登录，请使用粘贴 Token 登录"))
			return
		}
		var in struct {
			SiteID string `json:"siteId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		if err := openRelayLoginWindow(w, site); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/login/confirm", func(rw http.ResponseWriter, r *http.Request) {
		if isWeb(w) {
			fail(rw, errors.New("网页模式请使用粘贴 Token 登录"))
			return
		}
		var in struct {
			SiteID string `json:"siteId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		if err := confirmRelayLoginWindow(w, site); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/logout", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		closeRelayRechargeWindow(site.ID)
		closeRelayLoginWindowOnly(site.ID)
		clearRelayWebData(w, site)
		if err := clearRelayAuth(site.ID); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/recharge/open", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		if isWeb(w) {
			writeJSON(rw, map[string]any{"external": true, "url": site.RechargeURL})
			return
		}
		if err := openRelayRechargeWindow(w, site); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/checkin", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		st, err := adapter.Checkin(site, auth)
		if err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"checkin": st})
	})

	mux.HandleFunc("GET /api/relays/catalog", func(rw http.ResponseWriter, r *http.Request) {
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, r.URL.Query().Get("site"))
		if !ok {
			return
		}
		groups, err := adapter.FetchCatalog(site, auth)
		if err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"groups": groups})
	})

	mux.HandleFunc("GET /api/relays/keys", func(rw http.ResponseWriter, r *http.Request) {
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, r.URL.Query().Get("site"))
		if !ok {
			return
		}
		keys, err := adapter.ListKeys(site, auth)
		if err != nil {
			failRelay(rw, err)
			return
		}
		enrichRelayKeysWithProviders(site, keys)
		writeJSON(rw, map[string]any{"keys": keys})
	})

	mux.HandleFunc("POST /api/relays/keys/reveal", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
			ID     uint64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		key, err := adapter.RevealKey(site, auth, in.ID)
		if err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"key": key})
	})

	mux.HandleFunc("POST /api/relays/keys/create", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID   string `json:"siteId"`
			GroupID  uint64 `json:"groupId"`
			GroupKey string `json:"groupKey"`
			Model    string `json:"model"`
			Name     string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		key, err := adapter.CreateKey(site, auth, RelayCreateKeyReq{
			GroupID:  in.GroupID,
			GroupKey: in.GroupKey,
			Model:    in.Model,
			Name:     in.Name,
		})
		if err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"key": key})
	})

	mux.HandleFunc("POST /api/relays/keys/rename", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
			ID     uint64 `json:"id"`
			Name   string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		if err := adapter.RenameKey(site, auth, in.ID, in.Name); err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/keys/update", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID         string   `json:"siteId"`
			ID             uint64   `json:"id"`
			Name           *string  `json:"name"`
			Status         *string  `json:"status"`
			UnlimitedQuota *bool    `json:"unlimitedQuota"`
			RemainQuotaUSD *float64 `json:"remainQuota"`
			ExpiredTime    *int64   `json:"expiredTime"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		if err := adapter.UpdateKey(site, auth, RelayUpdateKeyReq{
			ID:             in.ID,
			Name:           in.Name,
			Status:         in.Status,
			UnlimitedQuota: in.UnlimitedQuota,
			RemainQuotaUSD: in.RemainQuotaUSD,
			ExpiredTime:    in.ExpiredTime,
		}); err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/keys/test", func(rw http.ResponseWriter, r *http.Request) {
		var in RelayKeyTestReq
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		auth := getRelayAuth(site.ID)
		writeJSON(rw, testRelayKey(site, auth, in))
	})

	mux.HandleFunc("POST /api/relays/keys/delete", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID string `json:"siteId"`
			ID     uint64 `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, auth, adapter, ok := requireRelaySiteAndAuth(rw, in.SiteID)
		if !ok {
			return
		}
		if err := adapter.DeleteKey(site, auth, in.ID); err != nil {
			failRelay(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/relays/import", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			SiteID    string   `json:"siteId"`
			Key       string   `json:"key"`
			Name      string   `json:"name"`
			GroupName string   `json:"groupName"`
			Platform  string   `json:"platform"`
			Model     string   `json:"model"`
			Agents    []string `json:"agents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		site, err := getRelaySite(in.SiteID)
		if err != nil {
			fail(rw, err)
			return
		}
		auth := getRelayAuth(site.ID)
		pid, applied, errs, err := importRelayKeyToMagpie(site, auth, in.Key, in.Name, in.GroupName, in.Platform, in.Model, in.Agents)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{
			"providerId":    pid,
			"appliedAgents": applied,
			"errors":        errs,
		})
	})

	mux.HandleFunc("GET /api/relays/records", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, map[string]any{"records": listRelayRecords()})
	})

	mux.HandleFunc("POST /api/relays/records/delete", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := deleteRelayRecord(in.ID); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"ok": true})
	})
}
