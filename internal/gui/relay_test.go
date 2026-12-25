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
