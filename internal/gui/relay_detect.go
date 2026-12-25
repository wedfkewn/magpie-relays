package gui

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/lazyre"
)

func allowRelayDetectRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("重定向次数过多")
	}
	u := req.URL
	if u == nil || (!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) {
		return http.ErrUseLastResponse
	}
	if u.User != nil {
		return http.ErrUseLastResponse
	}
	prev := via[len(via)-1].URL
	if prev != nil {
		// Refuse https -> http downgrade.
		if strings.EqualFold(prev.Scheme, "https") && strings.EqualFold(u.Scheme, "http") {
			return http.ErrUseLastResponse
		}
		// Allow redirects only to the same host (or adding/removing www.).
		ph := strings.ToLower(strings.TrimPrefix(prev.Hostname(), "www."))
		nh := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
		if ph != nh {
			return http.ErrUseLastResponse
		}
	}
	return nil
}

var (
	relayDetectClient = &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: allowRelayDetectRedirect,
	}
	reHTMLTitle = lazyre.New(`(?is)<title[^>]*>(.*?)</title>`)
)

func probeGet(targetURL string) (int, string, []byte, string, bool) {
	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, "", nil, "", false
	}
	req.Header.Set("Accept", "application/json, text/html;q=0.8")
	resp, err := relayDetectClient.Do(req)
	if err != nil {
		return 0, "", nil, "", false
	}
	defer resp.Body.Close()
	finalOrigin := ""
	if resp.Request != nil && resp.Request.URL != nil {
		finalOrigin = relayOriginFromURL(resp.Request.URL)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return resp.StatusCode, resp.Header.Get("Content-Type"), nil, finalOrigin, false
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), body, finalOrigin, true
}

func relayOriginFromURL(u *url.URL) string {
	if u == nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if port != "" {
		return scheme + "://" + host + ":" + port
	}
	return scheme + "://" + host
}

func detectRelaySite(rawURL string) (RelayDetectResult, error) {
	base, err := normalizeRelayBaseURL(rawURL)
	if err != nil {
		return RelayDetectResult{}, err
	}
	res := RelayDetectResult{
		BaseURL:      base,
		Kind:         RelayKindUnknown,
		KindLabel:    relayKindLabel(RelayKindUnknown),
		QuotaPerUnit: defaultRelayQuotaUnit,
		Candidates:   append([]RelayKind(nil), allRelayKinds...),
	}
	applyFinalBase := func(finalOrigin string) {
		if finalOrigin != "" && finalOrigin != base {
			res.BaseURL = finalOrigin
			base = finalOrigin
		}
	}

	// Step 1: Probe One API family /api/status
	if code, _, body, finalOrigin, ok := probeGet(base + "/api/status"); ok && code >= 200 && code < 300 && len(bytes.TrimSpace(body)) > 0 {
		var env struct {
			Success *bool          `json:"success"`
			Data    map[string]any `json:"data"`
		}
		if json.Unmarshal(body, &env) == nil && env.Success != nil && env.Data != nil {
			applyFinalBase(finalOrigin)
			data := env.Data
			res.SystemName = firstString(data, "system_name", "site_name")
			res.Version = firstString(data, "version")
			if qpu, qok := firstUint64(data, "quota_per_unit"); qok && qpu > 0 {
				res.QuotaPerUnit = int64(qpu)
			}
			if ci, cok := data["checkin_enabled"].(bool); cok && ci {
				res.CheckinSupported = true
			}
			lowBody := strings.ToLower(string(body))
			sysLow := strings.ToLower(res.SystemName)
			verLow := strings.ToLower(res.Version)

			switch {
			case strings.Contains(lowBody, "veloera") || strings.Contains(sysLow, "veloera") || strings.Contains(verLow, "veloera"):
				res.Kind = RelayKindVeloera
				res.DetectedBy = "/api/status (veloera)"
				res.AuthHeader = "Veloera-User"
				res.CheckinSupported = true
			case strings.Contains(lowBody, "done-hub") || strings.Contains(lowBody, "done hub") || strings.Contains(sysLow, "done hub"):
				res.Kind = RelayKindDoneHub
				res.DetectedBy = "/api/status (done-hub)"
			case strings.Contains(lowBody, "one-hub") || strings.Contains(lowBody, "one hub") || strings.Contains(sysLow, "one hub"):
				res.Kind = RelayKindOneHub
				res.DetectedBy = "/api/status (one-hub)"
			default:
				// Distinguish one-hub/done-hub vs new-api vs one-api with lightweight probes.
				if pCode, _, pBody, _, pok := probeGet(base + "/api/available_model"); pok && pCode == 200 && strings.Contains(string(pBody), `"success"`) {
					res.Kind = RelayKindOneHub
					res.DetectedBy = "/api/available_model"
				} else if _, hasNewAPIField := data["enable_batch_update"]; hasNewAPIField || hasAnyKey(data, "checkin_enabled", "mj_notify_enabled", "stripe_unit_price", "price") || strings.Contains(verLow, "new") {
					res.Kind = RelayKindNewAPI
					res.DetectedBy = "/api/status (new-api)"
					res.AuthHeader = defaultOneAPIHeaderName
				} else if prCode, _, prBody, _, prok := probeGet(base + "/api/pricing"); prok && prCode == 200 && strings.Contains(string(prBody), `"group_ratio"`) {
					res.Kind = RelayKindNewAPI
					res.DetectedBy = "/api/pricing"
					res.AuthHeader = defaultOneAPIHeaderName
				} else {
					res.Kind = RelayKindOneAPI
					res.DetectedBy = "/api/status (one-api)"
				}
			}
			res.KindLabel = relayKindLabel(res.Kind)
			res.RechargeURL = defaultRechargeURLFor(res.Kind, base)
			return res, nil
		}
	}

	// Step 2: Probe Sub2API endpoints (/api/v1/model-plaza or /api/v1/auth/me)
	for _, probe := range []string{"/api/v1/model-plaza", "/api/v1/auth/me"} {
		code, ct, body, finalOrigin, ok := probeGet(base + probe)
		if !ok {
			continue
		}
		isJSON := strings.Contains(strings.ToLower(ct), "application/json") || (len(body) > 0 && bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")))
		if !isJSON {
			continue
		}
		var env struct {
			Code    any    `json:"code"`
			Message string `json:"message"`
		}
		if (code == 200 || code == 401 || code == 403) && json.Unmarshal(body, &env) == nil && (env.Code != nil || env.Message != "") {
			applyFinalBase(finalOrigin)
			res.Kind = RelayKindSub2API
			res.KindLabel = relayKindLabel(RelayKindSub2API)
			res.DetectedBy = probe
			res.RechargeURL = defaultRechargeURLFor(RelayKindSub2API, base)
			return res, nil
		}
	}

	// Step 3: Fallback to HTML <title> clues
	if code, _, body, finalOrigin, ok := probeGet(base + "/"); ok && code >= 200 && code < 400 && len(body) > 0 {
		applyFinalBase(finalOrigin)
		if m := reHTMLTitle.FindSubmatch(body); len(m) == 2 {
			title := strings.ToLower(strings.TrimSpace(string(m[1])))
			switch {
			case strings.Contains(title, "sub2api"):
				res.Kind = RelayKindSub2API
				res.DetectedBy = "html title"
			case strings.Contains(title, "veloera"):
				res.Kind = RelayKindVeloera
				res.AuthHeader = "Veloera-User"
				res.CheckinSupported = true
				res.DetectedBy = "html title"
			case strings.Contains(title, "done hub") || strings.Contains(title, "done-hub"):
				res.Kind = RelayKindDoneHub
				res.DetectedBy = "html title"
			case strings.Contains(title, "one hub") || strings.Contains(title, "one-hub"):
				res.Kind = RelayKindOneHub
				res.DetectedBy = "html title"
			case strings.Contains(title, "new api") || strings.Contains(title, "new-api"):
				res.Kind = RelayKindNewAPI
				res.AuthHeader = defaultOneAPIHeaderName
				res.DetectedBy = "html title"
			case strings.Contains(title, "one api") || strings.Contains(title, "one-api"):
				res.Kind = RelayKindOneAPI
				res.DetectedBy = "html title"
			}
			if res.Kind != RelayKindUnknown {
				res.KindLabel = relayKindLabel(res.Kind)
				res.RechargeURL = defaultRechargeURLFor(res.Kind, base)
				if res.SystemName == "" {
					res.SystemName = strings.TrimSpace(string(m[1]))
				}
			}
		}
	}
	return res, nil
}

func hasAnyKey(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}
