package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDetectRelayKind(t *testing.T) {
	cases := []struct {
		name     string
		handler  func(w http.ResponseWriter, r *http.Request)
		wantKind RelayKind
		wantUnit int64
	}{
		{
			name: "new-api",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/status" {
					_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"Demo NewAPI","version":"v1.0.0","quota_per_unit":500000,"enable_batch_update":true,"checkin_enabled":true}}`))
					return
				}
				http.NotFound(w, r)
			},
			wantKind: RelayKindNewAPI,
			wantUnit: 500000,
		},
		{
			name: "veloera",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/status" {
					_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"Veloera Gateway","version":"v0.5.0-veloera","quota_per_unit":100000}}`))
					return
				}
				http.NotFound(w, r)
			},
			wantKind: RelayKindVeloera,
			wantUnit: 100000,
		},
		{
			name: "one-hub",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/status":
					_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"My Relay","quota_per_unit":500000}}`))
				case "/api/available_model":
					_, _ = w.Write([]byte(`{"success":true,"data":{"gpt-4o":{"groups":["default"]}}}`))
				default:
					http.NotFound(w, r)
				}
			},
			wantKind: RelayKindOneHub,
			wantUnit: 500000,
		},
		{
			name: "one-api",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/status" {
					_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"Classic One","quota_per_unit":500000}}`))
					return
				}
				http.NotFound(w, r)
			},
			wantKind: RelayKindOneAPI,
			wantUnit: 500000,
		},
		{
			name: "sub2api",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/model-plaza" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusUnauthorized)
					_, _ = w.Write([]byte(`{"code":401,"message":"unauthorized"}`))
					return
				}
				http.NotFound(w, r)
			},
			wantKind: RelayKindSub2API,
			wantUnit: 500000,
		},
		{
			name: "html-fallback-done-hub",
			handler: func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/" {
					w.Header().Set("Content-Type", "text/html")
					_, _ = w.Write([]byte(`<html><head><title>Done Hub Panel</title></head></html>`))
					return
				}
				http.NotFound(w, r)
			},
			wantKind: RelayKindDoneHub,
			wantUnit: 500000,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(tc.handler))
			defer srv.Close()
			res, err := detectRelaySite(srv.URL)
			if err != nil {
				t.Fatalf("detectRelaySite: %v", err)
			}
			if res.Kind != tc.wantKind || res.QuotaPerUnit != tc.wantUnit {
				t.Fatalf("got kind=%s unit=%d (by=%s), want kind=%s unit=%d", res.Kind, res.QuotaPerUnit, res.DetectedBy, tc.wantKind, tc.wantUnit)
			}
		})
	}
}

func TestRelaySiteStoreCRUD(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	if sites := listRelaySites(); len(sites) != 0 {
		t.Fatalf("expected empty initial sites, got %+v", sites)
	}
	saved, err := saveRelaySite(RelaySite{
		Name:    "Sub2 Relay",
		BaseURL: "https://sub2.example.com/",
		Kind:    RelayKindSub2API,
	})
	if err != nil {
		t.Fatalf("saveRelaySite: %v", err)
	}
	if saved.BaseURL != "https://sub2.example.com" || saved.RechargeURL != "https://sub2.example.com/purchase" {
		t.Fatalf("unexpected saved site: %+v", saved)
	}
	if err := saveRelayAuth(saved.ID, RelayAuth{Token: "tok-sub2-123"}); err != nil {
		t.Fatal(err)
	}
	sites := listRelaySites()
	if len(sites) != 1 || !sites[0].LoggedIn || sites[0].AuthMode != "token" {
		t.Fatalf("unexpected listed sites: %+v", sites)
	}
	if err := deleteRelaySite(saved.ID); err != nil {
		t.Fatalf("deleteRelaySite: %v", err)
	}
	if sites := listRelaySites(); len(sites) != 0 {
		t.Fatalf("expected empty sites after delete, got %+v", sites)
	}
}

func TestOneAPIAdapterFlow(t *testing.T) {
	var lastPutBody map[string]any
	var lastUserHeader string
	var checkinPressed bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastUserHeader = r.Header.Get("New-Api-User")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/user/self":
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":42,"username":"alice","quota":1500000,"used_quota":250000,"group":"vip"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/user/checkin":
			_, _ = w.Write([]byte(`{"success":true,"data":{"enabled":true,"checked_in_today":false}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/user/checkin":
			checkinPressed = true
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota_awarded":50000}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/token/":
			if r.URL.Query().Get("p") == "0" {
				_, _ = w.Write([]byte(`{"success":true,"data":{"total":1,"items":[{"id":7,"name":"Primary","key":"sk-abcd****wxyz","status":1,"remain_quota":1000000,"unlimited_quota":false,"expired_time":1900000000,"group":"vip"}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"total":1,"items":[]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/token/7/key":
			// New API stores raw key without sk- prefix
			_, _ = w.Write([]byte(`{"success":true,"data":{"key":"abcdef123456wxyz"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/token/7":
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":7,"name":"Primary","remain_quota":1000000,"unlimited_quota":false,"expired_time":1900000000,"model_limits":"gpt-4o","model_limits_enabled":true,"group":"vip"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/token/":
			_ = json.NewDecoder(r.Body).Decode(&lastPutBody)
			_, _ = w.Write([]byte(`{"success":true,"data":null}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/pricing":
			_, _ = w.Write([]byte(`{"success":true,"data":[{"model_name":"claude-sonnet-4-5","enable_groups":["vip"],"supported_endpoint_types":["anthropic"]},{"model_name":"gpt-4o","enable_groups":["default","vip"],"supported_endpoint_types":["openai"]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	site := RelaySite{
		ID:               "test-newapi",
		Name:             "Demo",
		BaseURL:          srv.URL,
		Kind:             RelayKindNewAPI,
		QuotaPerUnit:     500000,
		AuthHeader:       "New-Api-User",
		CheckinSupported: true,
	}
	auth := RelayAuth{Token: "sys-tok-xyz", UserID: "42"}
	adapter := oneAPIAdapter{kind: RelayKindNewAPI}

	prof, err := adapter.FetchProfile(site, auth)
	if err != nil {
		t.Fatalf("FetchProfile: %v", err)
	}
	if lastUserHeader != "42" || prof.Balance == nil || *prof.Balance != 3 || prof.Checkin == nil || !prof.Checkin.Supported || prof.Checkin.CheckedIn {
		t.Fatalf("unexpected profile=%+v header=%q", prof, lastUserHeader)
	}

	ci, err := adapter.Checkin(site, auth)
	if err != nil || !checkinPressed || !ci.CheckedIn || ci.Quota == nil || *ci.Quota != 0.1 {
		t.Fatalf("unexpected checkin=%+v err=%v pressed=%v", ci, err, checkinPressed)
	}

	keys, err := adapter.ListKeys(site, auth)
	if err != nil || len(keys) != 1 || !keys[0].Masked || keys[0].RemainQuota == nil || *keys[0].RemainQuota != 2 {
		t.Fatalf("unexpected keys=%+v err=%v", keys, err)
	}

	fullKey, err := adapter.RevealKey(site, auth, 7)
	if err != nil || fullKey != "sk-abcdef123456wxyz" {
		t.Fatalf("RevealKey = %q, %v", fullKey, err)
	}

	if err := adapter.RenameKey(site, auth, 7, "Renamed Key"); err != nil {
		t.Fatalf("RenameKey: %v", err)
	}
	if lastPutBody["name"] != "Renamed Key" || lastPutBody["remain_quota"] != float64(1000000) || lastPutBody["expired_time"] != float64(1900000000) || lastPutBody["model_limits"] != "gpt-4o" {
		t.Fatalf("RenameKey did not preserve original fields: %+v", lastPutBody)
	}

	groups, err := adapter.FetchCatalog(site, auth)
	if err != nil || len(groups) < 2 {
		t.Fatalf("FetchCatalog = %+v, %v", groups, err)
	}

	cfg := adapter.ProviderConfig(site, auth, fullKey, "Demo Key", "vip", "anthropic", "claude-sonnet-4-5")
	if cfg.Anthropic != srv.URL || cfg.BalanceURL != srv.URL+"/api/user/self" || cfg.BalancePath != "$data.quota / 500000" || cfg.BalanceToken != "sys-tok-xyz" || cfg.Headers["New-Api-User"] != "42" {
		t.Fatalf("unexpected ProviderConfig: %+v", cfg)
	}
}

func TestRelayCallbackURI(t *testing.T) {
	path, err := newRelayAttemptPath()
	if err != nil {
		t.Fatalf("newRelayAttemptPath: %v", err)
	}
	if !strings.HasPrefix(path, relayCallbackPrefix) || len(path) != len(relayCallbackPrefix)+32 {
		t.Fatalf("unexpected attempt path: %q", path)
	}

	p := parseRelayCallbackURI("https://sub2.example.com"+path+"#token=jwt.a%2Bb%2Fc.d%3D%3D", "https://sub2.example.com", path)
	if !p.Matched || p.Token != "jwt.a+b/c.d==" || p.CookieReady {
		t.Fatalf("unexpected token payload: %+v", p)
	}

	p2 := parseRelayCallbackURI("https://relay.example.com"+path+"#cookieReady=1&userId=123", "https://relay.example.com", path)
	if !p2.Matched || !p2.CookieReady || p2.UserID != "123" {
		t.Fatalf("unexpected cookie payload: %+v", p2)
	}

	p3 := parseRelayCallbackURI("https://sub2.example.com:443"+path+"#diag=path%3D%2Flogin%26auth%3D0%26status%3D401", "https://sub2.example.com", path)
	if !p3.Matched || p3.Diag != "path=/login&auth=0&status=401" {
		t.Fatalf("unexpected diag payload: %+v", p3)
	}
	if msg := formatRelayDiagMessage(p3.Diag); !strings.Contains(msg, "/login") || !strings.Contains(msg, "401") {
		t.Fatalf("unexpected diag msg: %q", msg)
	}

	for _, bad := range []string{
		"http://sub2.example.com" + path + "#token=x",
		"https://evil.example" + path + "#token=x",
		"https://user@sub2.example.com" + path + "#token=x",
		"https://sub2.example.com:8443" + path + "#token=x",
		"https://sub2.example.com/__magpie_relay_login/other#token=x",
	} {
		if parseRelayCallbackURI(bad, "https://sub2.example.com", path).Matched {
			t.Fatalf("expected reject for %q", bad)
		}
	}
}

func TestRelayRechargeNavigationAndResult(t *testing.T) {
	for _, okURL := range []string{
		"about:blank",
		"https://sub2.example.com/purchase",
		"https://docs.example.com/recharge?singleDoc",
	} {
		if !isRelayRechargeNavigation(okURL) {
			t.Fatalf("expected allow for %q", okURL)
		}
	}
	for _, badURL := range []string{
		"http://sub2.example.com/purchase",
		"https://user@sub2.example.com/purchase",
		"https://localhost/foo",
		"https://foo.localhost/bar",
		"file:///etc/passwd",
	} {
		if isRelayRechargeNavigation(badURL) {
			t.Fatalf("expected reject for %q", badURL)
		}
	}
	if !isRelayPaymentResult("https://sub2.example.com/payment/result?id=1", "https://sub2.example.com") {
		t.Fatalf("expected payment result match")
	}
	if !isRelayPaymentResult("https://relay.example.com/topup/result?ok=1", "https://relay.example.com") {
		t.Fatalf("expected topup result match")
	}
	for _, bad := range []string{
		"https://sub2.example.com/purchase",
		"https://sub2.example.com:8443/payment/result",
		"https://evil.example/payment/result",
	} {
		if isRelayPaymentResult(bad, "https://sub2.example.com") {
			t.Fatalf("expected payment result reject for %q", bad)
		}
	}
}

func TestSub2APIKeysAndRecords(t *testing.T) {
	arr := json.RawMessage(`[
		{"id": 1, "name": "Relay Key deepseek-v4.1-flash", "key": "sk-abc-123", "group_id": 7, "group": {"name": "DeepSeek"}, "status": "active"},
		{"id": 2, "name": "Empty", "key": "   "}
	]`)
	keys := parseSub2APIKeysPayload(arr)
	if len(keys) != 1 || keys[0].Key != "sk-abc-123" || keys[0].GroupName != "DeepSeek" || keys[0].ID == nil || *keys[0].ID != 1 {
		t.Fatalf("unexpected keys: %+v", keys)
	}

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := appendRelayRecord(RelayAddedRecord{ID: "rec-1", SiteID: "sub2", ProviderID: "p1", ProviderName: "P1", Model: "m1", CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}
	if err := appendRelayRecord(RelayAddedRecord{ID: "rec-2", SiteID: "sub2", ProviderID: "p2", ProviderName: "P2", Model: "m2", CreatedAt: 200}); err != nil {
		t.Fatal(err)
	}
	if err := appendRelayRecord(RelayAddedRecord{ID: "rec-1-dup", SiteID: "sub2", ProviderID: "p1", ProviderName: "P1", Model: "m1", CreatedAt: 150}); err != nil {
		t.Fatal(err)
	}
	recs, err := loadRelayRecords()
	if err != nil || len(recs) != 2 || recs[0].ID != "rec-1-dup" {
		t.Fatalf("loadRelayRecords = %+v, %v", recs, err)
	}
	if err := deleteRelayRecord("rec-1-dup"); err != nil {
		t.Fatal(err)
	}
	recs, err = loadRelayRecords()
	if err != nil || len(recs) != 1 || recs[0].ID != "rec-2" {
		t.Fatalf("after delete: %+v, %v", recs, err)
	}
}

func TestDeleteRelayRecordHidesProvider(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	if err := appendRelayRecord(RelayAddedRecord{ID: "rec-a", SiteID: "s1", ProviderID: "prov-x", ProviderName: "PX", Model: "gpt-4o", CreatedAt: 100}); err != nil {
		t.Fatal(err)
	}
	if err := deleteRelayRecord("rec-a"); err != nil {
		t.Fatal(err)
	}
	hidden := loadRelayHiddenProviders()
	if !hidden["prov-x"] {
		t.Fatalf("expected prov-x hidden after deleting its last record, got %+v", hidden)
	}
	// Re-importing the same provider should unhide it.
	if err := appendRelayRecord(RelayAddedRecord{ID: "rec-b", SiteID: "s1", ProviderID: "prov-x", ProviderName: "PX", Model: "gpt-4o", CreatedAt: 200}); err != nil {
		t.Fatal(err)
	}
	hidden = loadRelayHiddenProviders()
	if hidden["prov-x"] {
		t.Fatalf("expected prov-x unhidden after re-import, got %+v", hidden)
	}
}

func TestRelayOriginMatchingAndDupSites(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	if relayOriginOf("https://api.foo.com:443/v1") != "https://api.foo.com" {
		t.Fatalf("expected default port normalized, got %q", relayOriginOf("https://api.foo.com:443/v1"))
	}
	if relayOriginOf("https://api.foo.com.evil.com/v1") == relayOriginOf("https://api.foo.com") {
		t.Fatalf("prefix domain collision must not match")
	}
	if relayOriginOf("https://api.foo.com:8443/v1") == relayOriginOf("https://api.foo.com") {
		t.Fatalf("different port must not match")
	}

	s1, err := saveRelaySite(RelaySite{Name: "One", BaseURL: "https://dup.example.com", Kind: RelayKindNewAPI})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := saveRelaySite(RelaySite{Name: "Two", BaseURL: "https://dup.example.com:443/", Kind: RelayKindOneAPI}); err == nil {
		t.Fatalf("expected duplicate BaseURL rejection")
	}
	// Editing the same site must succeed.
	s1.Name = "One Updated"
	if _, err := saveRelaySite(s1); err != nil {
		t.Fatalf("editing self should succeed: %v", err)
	}
}

func TestDetectRelayRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/status" {
			_, _ = w.Write([]byte(`{"success":true,"data":{"system_name":"Redirected","enable_batch_update":true,"quota_per_unit":500000}}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Same hostname redirect (loopback IP -> loopback IP on target port)
		http.Redirect(w, r, target.URL+r.URL.Path, http.StatusFound)
	}))
	defer redirector.Close()

	res, err := detectRelaySite(redirector.URL)
	if err != nil {
		t.Fatalf("detectRelaySite redirect: %v", err)
	}
	if res.Kind != RelayKindNewAPI || res.BaseURL != target.URL {
		t.Fatalf("got kind=%s base=%s, want new-api base=%s", res.Kind, res.BaseURL, target.URL)
	}
}

func TestOneAPIAdvancedFlow(t *testing.T) {
	var lastPut map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/pricing":
			_, _ = w.Write([]byte(`{"success":true,"group_ratio":{"vip":0.5,"admin-only":0.1},"data":[{"model_name":"gpt-4o","enable_groups":["vip","admin-only"],"supported_endpoint_types":["openai"],"quota_type":0,"model_ratio":2.5,"completion_ratio":4},{"model_name":"flux","enable_groups":["vip"],"supported_endpoint_types":["openai"],"quota_type":1,"model_price":0.03}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/user/self/groups":
			_, _ = w.Write([]byte(`{"success":true,"data":{"vip":{"desc":"VIP Group","ratio":0.4}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/available_model":
			_, _ = w.Write([]byte(`{"success":true,"data":{"gpt-4o":{"groups":["team-a","team-b"]}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/token/":
			p := r.URL.Query().Get("p")
			if p == "0" {
				_, _ = w.Write([]byte(`{"success":true,"data":{"total":1,"items":[{"id":10,"name":"DupName","key":"sk-old","status":1}]}}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"total":1,"items":[]}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/token/":
			_, _ = w.Write([]byte(`{"success":true,"data":null}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/token/10":
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":10,"name":"DupName","status":1,"remain_quota":500000,"unlimited_quota":false,"expired_time":-1,"model_limits":"gpt-4o"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/token/":
			_ = json.NewDecoder(r.Body).Decode(&lastPut)
			_, _ = w.Write([]byte(`{"success":true,"data":null}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	site := RelaySite{ID: "adv", Name: "Adv", BaseURL: srv.URL, Kind: RelayKindNewAPI, QuotaPerUnit: 500000}
	auth := RelayAuth{Cookies: "session=abc", UserID: "7"}
	adapter := oneAPIAdapter{kind: RelayKindNewAPI}

	// Groups filtered by /api/user/self/groups, preferring self ratio (0.4) and carrying pricing.
	groups, err := adapter.FetchCatalog(site, auth)
	if err != nil || len(groups) != 1 || groups[0].Key != "vip" || groups[0].Ratio == nil || *groups[0].Ratio != 0.4 {
		t.Fatalf("unexpected filtered groups: %+v err=%v", groups, err)
	}
	if len(groups[0].Models) != 2 || groups[0].Models[0].ModelPrice == nil || *groups[0].Models[0].ModelPrice != 0.03 {
		t.Fatalf("expected pricing metadata on models: %+v", groups[0].Models)
	}

	// One Hub preserves real group buckets.
	ohGroups := (oneAPIAdapter{kind: RelayKindOneHub}).fetchOneHubCatalog(site, auth)
	if len(ohGroups) != 2 || ohGroups[0].Key != "team-a" || ohGroups[1].Key != "team-b" {
		t.Fatalf("unexpected one-hub groups: %+v", ohGroups)
	}

	// CreateKey fallback must NOT match pre-existing id=10 even with identical name.
	if _, err := adapter.CreateKey(site, auth, RelayCreateKeyReq{Name: "DupName"}); err == nil {
		t.Fatalf("expected CreateKey error when only pre-existing key matches name")
	}

	// UpdateKey preserves model_limits while updating status, quota, expiry.
	newStatus := "disabled"
	newQuota := 12.5
	newExp := int64(1999999999)
	if err := adapter.UpdateKey(site, auth, RelayUpdateKeyReq{
		ID: 10, Status: &newStatus, RemainQuotaUSD: &newQuota, ExpiredTime: &newExp,
	}); err != nil {
		t.Fatalf("UpdateKey: %v", err)
	}
	if lastPut["status"] != float64(2) || lastPut["remain_quota"] != float64(6250000) || lastPut["unlimited_quota"] != false || lastPut["expired_time"] != float64(1999999999) || lastPut["model_limits"] != "gpt-4o" {
		t.Fatalf("unexpected UpdateKey PUT body: %+v", lastPut)
	}

	// Cookie-only ProviderConfig populates Cookie header and BalanceURL.
	cfg := adapter.ProviderConfig(site, auth, "abcdef", "Adv", "vip", "openai", "gpt-4o")
	if cfg.Key != "sk-abcdef" || cfg.BalanceURL != srv.URL+"/api/user/self" || cfg.Headers["Cookie"] != "session=abc" || cfg.Headers["New-Api-User"] != "7" {
		t.Fatalf("unexpected Cookie-only ProviderConfig: %+v", cfg)
	}
}

func TestParseRelayPasteInput(t *testing.T) {
	curl := `curl 'https://relay.example.com/api/user/self' \
  -H 'authorization: Bearer eyJ.abc.def' \
  -H 'Cookie: session=xyz; foo=bar' \
  -H 'New-Api-User: 17217'`
	res, err := parseRelayPasteInput(curl, "New-Api-User", "")
	if err != nil {
		t.Fatalf("parse curl: %v", err)
	}
	if res.Token != "eyJ.abc.def" || res.Cookies != "session=xyz; foo=bar" || res.UserID != "17217" || res.DetectedMode != "both" {
		t.Fatalf("unexpected curl result: %+v", res)
	}
	if strings.Contains(res.Summary, "eyJ") || strings.Contains(res.Summary, "xyz") {
		t.Fatalf("summary must not leak secrets: %q", res.Summary)
	}

	ck, err := parseRelayPasteInput("session=onlycookie; theme=dark", "", "42")
	if err != nil || ck.DetectedMode != "cookie" || ck.UserID != "42" {
		t.Fatalf("unexpected cookie result: %+v err=%v", ck, err)
	}

	tok, err := parseRelayPasteInput("Bearer plain.jwt.tok", "", "")
	if err != nil || tok.DetectedMode != "token" || tok.Token != "plain.jwt.tok" {
		t.Fatalf("unexpected bearer result: %+v err=%v", tok, err)
	}
}

func TestRelayOverviewAndCheckinAll(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	checkedIn := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/user/self":
			_, _ = w.Write([]byte(`{"success":true,"data":{"id":1,"quota":1000000,"used_quota":250000}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/user/checkin":
			if checkedIn {
				_, _ = w.Write([]byte(`{"success":true,"data":{"enabled":true,"checked_in_today":true}}`))
			} else {
				_, _ = w.Write([]byte(`{"success":true,"data":{"enabled":true,"checked_in_today":false}}`))
			}
		case r.Method == http.MethodPost && r.URL.Path == "/api/user/checkin":
			checkedIn = true
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota_awarded":25000}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	site, err := saveRelaySite(RelaySite{
		Name:             "AutoCI",
		BaseURL:          srv.URL,
		Kind:             RelayKindNewAPI,
		QuotaPerUnit:     500000,
		CheckinSupported: true,
		AutoCheckin:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveRelayAuth(site.ID, RelayAuth{Token: "tok", UserID: "1"}); err != nil {
		t.Fatal(err)
	}

	ov := fetchRelayOverview(true)
	if ov.LoggedInCount != 1 || ov.TotalBalance != 2 || ov.CheckinTotal != 1 || ov.CheckinDone != 0 {
		t.Fatalf("unexpected overview: %+v", ov)
	}

	ci1 := checkinAllRelays(true)
	if len(ci1) != 1 || ci1[0].Status != "ok" || !ci1[0].AutoSaved {
		t.Fatalf("unexpected first auto checkin: %+v", ci1)
	}
	// Second auto check-in on the same day must skip.
	ci2 := checkinAllRelays(true)
	if len(ci2) != 1 || ci2[0].Status != "skipped" {
		t.Fatalf("expected skipped on repeat auto checkin, got %+v", ci2)
	}
}

func TestRelayKeyHealthProbe(t *testing.T) {
	secret := "sk-super-secret-value-12345"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") == "Bearer "+secret || r.Header.Get("x-api-key") == secret {
				_, _ = w.Write([]byte(`{"data":[{"id":"gpt-4o"}]}`))
				return
			}
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"message":"invalid key ` + r.Header.Get("Authorization") + `"}}`))
		case "/v1/chat/completions":
			_, _ = w.Write([]byte(`{"id":"chatcmpl-1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	site := RelaySite{Name: "Probe", BaseURL: srv.URL, Kind: RelayKindNewAPI}
	okRes := testRelayKey(site, RelayAuth{}, RelayKeyTestReq{Key: secret, Platform: "openai"})
	if !okRes.OK || okRes.Status != 200 {
		t.Fatalf("expected OK probe, got %+v", okRes)
	}
	deepRes := testRelayKey(site, RelayAuth{}, RelayKeyTestReq{Key: secret, Platform: "openai", Model: "gpt-4o", Deep: true})
	if !deepRes.OK {
		t.Fatalf("expected OK deep probe, got %+v", deepRes)
	}
	badRes := testRelayKey(site, RelayAuth{}, RelayKeyTestReq{Key: "sk-bad-secret-value-999", Platform: "openai"})
	if badRes.OK || strings.Contains(badRes.Message, "sk-bad-secret-value-999") {
		t.Fatalf("expected sanitized failure, got %+v", badRes)
	}
}

func TestRelaySitesExportImportAndReorder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	s1, err := saveRelaySite(RelaySite{Name: "A", BaseURL: "https://a.example.com", Kind: RelayKindNewAPI})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := saveRelaySite(RelaySite{Name: "B", BaseURL: "https://b.example.com", Kind: RelayKindSub2API, Pinned: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := saveRelayAuth(s1.ID, RelayAuth{Token: "never-export-me"}); err != nil {
		t.Fatal(err)
	}
	listed := listRelaySites()
	if listed[0].ID != s2.ID {
		t.Fatalf("expected pinned site B first, got %+v", listed)
	}
	bundle := exportRelaySites()
	raw, _ := json.Marshal(bundle)
	if strings.Contains(string(raw), "never-export-me") {
		t.Fatalf("export must never contain credentials: %s", string(raw))
	}

	// Re-import into fresh dir.
	dir2 := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir2)
	res := importRelaySites(bundle, false)
	if res.Added != 2 || res.Skipped != 0 {
		t.Fatalf("unexpected import result: %+v", res)
	}
	// Duplicate import skips without overwrite.
	res2 := importRelaySites(bundle, false)
	if res2.Added != 0 || res2.Skipped != 2 {
		t.Fatalf("unexpected duplicate import result: %+v", res2)
	}
	// Reorder unpinned sites works cleanly.
	if err := reorderRelaySites([]string{res.Sites[1].ID, res.Sites[0].ID}); err != nil {
		t.Fatal(err)
	}
}
