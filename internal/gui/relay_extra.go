package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// tokenizeShellLine splits a pasted curl snippet into tokens without invoking any shell.
func tokenizeShellLine(raw string) []string {
	// Normalize backslash line continuations (Unix \) and PowerShell backtick (`) continuations.
	s := strings.ReplaceAll(raw, "\\\r\n", " ")
	s = strings.ReplaceAll(s, "\\\n", " ")
	s = strings.ReplaceAll(s, "`\r\n", " ")
	s = strings.ReplaceAll(s, "`\n", " ")
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")

	var tokens []string
	var cur strings.Builder
	inToken := false
	quote := rune(0)

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			if quote == '"' && r == '\\' && i+1 < len(runes) {
				next := runes[i+1]
				if next == '"' || next == '\\' || next == '$' {
					cur.WriteRune(next)
					i++
					continue
				}
			}
			cur.WriteRune(r)
			continue
		}
		if r == '$' && i+1 < len(runes) && runes[i+1] == '\'' {
			// Handle bash $'...' quoting commonly emitted by browser DevTools Copy as cURL.
			inToken = true
			i += 2
			for i < len(runes) && runes[i] != '\'' {
				if runes[i] == '\\' && i+1 < len(runes) {
					next := runes[i+1]
					switch next {
					case 'n':
						cur.WriteByte('\n')
					case 'r':
						cur.WriteByte('\r')
					case 't':
						cur.WriteByte('\t')
					default:
						cur.WriteRune(next)
					}
					i += 2
					continue
				}
				cur.WriteRune(runes[i])
				i++
			}
			continue
		}
		if r == '\'' || r == '"' {
			inToken = true
			quote = r
			continue
		}
		if r == '\\' && i+1 < len(runes) {
			inToken = true
			cur.WriteRune(runes[i+1])
			i++
			continue
		}
		if r == ' ' || r == '\t' {
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		inToken = true
		cur.WriteRune(r)
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func parseRelayPasteInput(raw, defaultHeader, userIDOverride string) (RelayPasteLoginResult, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return RelayPasteLoginResult{}, errors.New("粘贴内容不能为空")
	}

	var token, cookies, userID string
	defaultHdrLow := strings.ToLower(strings.TrimSpace(defaultHeader))
	applyHeader := func(name, val string) {
		n := strings.ToLower(strings.TrimSpace(name))
		v := strings.TrimSpace(val)
		if v == "" {
			return
		}
		switch {
		case n == "authorization":
			if len(v) > 7 && strings.EqualFold(v[:7], "bearer ") {
				token = strings.TrimSpace(v[7:])
			} else if token == "" {
				token = v
			}
		case n == "cookie":
			if cookies == "" {
				cookies = v
			} else {
				cookies = cookies + "; " + v
			}
		case n == "new-api-user" || n == "veloera-user" || n == "x-user-id" || (defaultHdrLow != "" && n == defaultHdrLow):
			userID = v
		}
	}

	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "curl ") || strings.HasPrefix(low, "curl.exe ") || strings.Contains(low, " -h ") || strings.Contains(low, "--header ") || strings.Contains(low, " -b ") || strings.Contains(low, "--cookie ") {
		toks := tokenizeShellLine(trimmed)
		for i := 0; i < len(toks); i++ {
			t := toks[i]
			switch {
			case (t == "-H" || t == "--header") && i+1 < len(toks):
				if k, v, ok := strings.Cut(toks[i+1], ":"); ok {
					applyHeader(k, v)
				}
				i++
			case strings.HasPrefix(t, "--header="):
				if k, v, ok := strings.Cut(strings.TrimPrefix(t, "--header="), ":"); ok {
					applyHeader(k, v)
				}
			case (t == "-b" || t == "--cookie") && i+1 < len(toks):
				applyHeader("cookie", toks[i+1])
				i++
			case strings.HasPrefix(t, "--cookie="):
				applyHeader("cookie", strings.TrimPrefix(t, "--cookie="))
			}
		}
	} else if strings.Contains(trimmed, "\n") && strings.Contains(trimmed, ":") {
		// Raw HTTP header lines copied from DevTools.
		for _, line := range strings.Split(trimmed, "\n") {
			if k, v, ok := strings.Cut(line, ":"); ok {
				applyHeader(k, v)
			}
		}
	} else if len(trimmed) > 7 && strings.EqualFold(trimmed[:7], "bearer ") {
		token = strings.TrimSpace(trimmed[7:])
	} else if strings.HasPrefix(low, "cookie:") {
		cookies = strings.TrimSpace(trimmed[7:])
	} else if strings.Contains(trimmed, "=") && (strings.Contains(trimmed, ";") || strings.Contains(low, "session=") || strings.Contains(low, "token=")) && !strings.Contains(trimmed, ".") {
		cookies = trimmed
	} else if strings.Contains(trimmed, "=") && strings.Contains(trimmed, ";") {
		cookies = trimmed
	} else {
		token = trimmed
	}

	if uid := strings.TrimSpace(userIDOverride); uid != "" {
		userID = uid
	}
	if token == "" && cookies == "" {
		return RelayPasteLoginResult{}, errors.New("未识别到有效的 Token 或 Cookie，请粘贴完整 cURL 命令、Cookie 或 Access Token")
	}

	parts := make([]string, 0, 3)
	mode := ""
	switch {
	case token != "" && cookies != "":
		mode = "both"
		parts = append(parts, "Token + Cookie")
	case token != "":
		mode = "token"
		parts = append(parts, "Bearer Token")
	default:
		mode = "cookie"
		parts = append(parts, "Cookie 会话")
	}
	if userID != "" {
		parts = append(parts, "User ID "+userID)
	}
	return RelayPasteLoginResult{
		Token:        token,
		Cookies:      cookies,
		UserID:       userID,
		DetectedMode: mode,
		Summary:      strings.Join(parts, " · "),
	}, nil
}

func probeSiteReachability(site RelaySite) (bool, int64, string) {
	path := "/api/status"
	if site.Kind == RelayKindSub2API {
		path = "/api/v1/model-plaza"
	}
	client := &http.Client{
		Timeout:       6 * time.Second,
		CheckRedirect: allowRelayDetectRedirect,
	}
	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, site.BaseURL+path, nil)
	if err != nil {
		return false, 0, err.Error()
	}
	resp, err := client.Do(req)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return false, ms, err.Error()
	}
	_ = resp.Body.Close()
	// Any HTTP response below 500 (including 401/403) proves the site is reachable.
	return resp.StatusCode < 500, ms, ""
}

func fetchRelayOverview(probeOffline bool) RelayOverviewResult {
	sites := listRelaySites()
	out := RelayOverviewResult{
		Sites:     make([]RelaySiteOverview, len(sites)),
		CheckedAt: time.Now().UnixMilli(),
	}
	if len(sites) == 0 {
		return out
	}

	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, s := range sites {
		wg.Add(1)
		go func(idx int, site RelaySite) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			item := RelaySiteOverview{
				SiteID: site.ID,
				Name:   site.Name,
				Kind:   site.Kind,
			}
			auth := getRelayAuth(site.ID)
			if !auth.hasCred() {
				if probeOffline {
					ok, ms, errMsg := probeSiteReachability(site)
					item.Reachable = &ok
					item.LatencyMs = ms
					if !ok && errMsg != "" {
						item.Error = errMsg
					}
				}
				out.Sites[idx] = item
				return
			}
			adapter, err := relayAdapterFor(site.Kind)
			if err != nil {
				item.Error = err.Error()
				out.Sites[idx] = item
				return
			}
			start := time.Now()
			prof, err := adapter.FetchProfile(site, auth)
			item.LatencyMs = time.Since(start).Milliseconds()
			if err != nil {
				reach := !strings.Contains(err.Error(), "timeout") && !strings.Contains(err.Error(), "connection refused")
				item.Reachable = &reach
				item.Expired = errors.Is(err, errRelayUnauthorized)
				item.Error = err.Error()
				out.Sites[idx] = item
				return
			}
			reach := true
			item.Reachable = &reach
			item.LoggedIn = true
			item.Balance = prof.Balance
			item.UsedQuota = prof.UsedQuota
			item.Checkin = prof.Checkin
			if prof.UserID != "" && auth.UserID == "" {
				auth.UserID = prof.UserID
				_ = saveRelayAuth(site.ID, auth)
			}
			out.Sites[idx] = item
		}(i, s)
	}
	wg.Wait()

	for _, it := range out.Sites {
		if it.LoggedIn {
			out.LoggedInCount++
		}
		if it.Balance != nil {
			out.TotalBalance += *it.Balance
		}
		if it.UsedQuota != nil {
			out.TotalUsed += *it.UsedQuota
		}
		if it.Checkin != nil && it.Checkin.Supported {
			out.CheckinTotal++
			if it.Checkin.CheckedIn {
				out.CheckinDone++
			}
		}
	}
	return out
}

func checkinAllRelays(onlyAuto bool) []RelayCheckinAllItem {
	sites := listRelaySites()
	today := time.Now().Format("2006-01-02")
	results := make([]RelayCheckinAllItem, len(sites))

	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, s := range sites {
		wg.Add(1)
		go func(idx int, site RelaySite) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			item := RelayCheckinAllItem{
				SiteID: site.ID,
				Name:   site.Name,
				Status: "skipped",
			}
			if onlyAuto && (!site.AutoCheckin || site.LastAutoCheckinDate == today) {
				item.Message = "未启用自动签到或今日已执行"
				results[idx] = item
				return
			}
			auth := getRelayAuth(site.ID)
			if !auth.hasCred() {
				item.Message = "未登录"
				results[idx] = item
				return
			}
			if !site.CheckinSupported && !isOneAPIFamily(site.Kind) {
				item.Message = "不支持签到"
				results[idx] = item
				return
			}
			if site.Kind == RelayKindOneAPI || site.Kind == RelayKindOneHub || site.Kind == RelayKindDoneHub {
				if !site.CheckinSupported {
					item.Message = "不支持签到"
					results[idx] = item
					return
				}
			}
			adapter, err := relayAdapterFor(site.Kind)
			if err != nil {
				item.Status = "error"
				item.Error = err.Error()
				results[idx] = item
				return
			}
			if prof, perr := adapter.FetchProfile(site, auth); perr == nil && prof != nil && prof.Checkin != nil {
				if !prof.Checkin.Supported {
					item.Message = "站点未开启签到"
					results[idx] = item
					return
				}
				if prof.Checkin.CheckedIn {
					item.Status = "already"
					item.Message = "今日已签到"
					if onlyAuto {
						_ = markSiteAutoCheckinDate(site.ID, today)
						item.AutoSaved = true
					}
					results[idx] = item
					return
				}
			}
			st, err := adapter.Checkin(site, auth)
			if err != nil {
				item.Status = "error"
				item.Error = err.Error()
				results[idx] = item
				return
			}
			if st != nil && strings.Contains(st.Message, "已签到") {
				item.Status = "already"
			} else {
				item.Status = "ok"
			}
			if st != nil {
				item.Quota = st.Quota
				item.Message = st.Message
			}
			if onlyAuto {
				_ = markSiteAutoCheckinDate(site.ID, today)
				item.AutoSaved = true
			}
			results[idx] = item
		}(i, s)
	}
	wg.Wait()
	return results
}

func scrubRelaySecret(msg, secret string) string {
	s := msg
	if secret != "" {
		s = strings.ReplaceAll(s, secret, "***")
		if raw := strings.TrimPrefix(strings.TrimPrefix(secret, "sk-"), "SK-"); len(raw) >= 6 {
			s = strings.ReplaceAll(s, raw, "***")
		}
	}
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

func testRelayKey(site RelaySite, auth RelayAuth, req RelayKeyTestReq) RelayKeyTestResult {
	key := strings.TrimSpace(req.Key)
	if (key == "" || strings.Contains(key, "*")) && req.ID > 0 && auth.hasCred() {
		if adapter, err := relayAdapterFor(site.Kind); err == nil {
			if revealed, rerr := adapter.RevealKey(site, auth, req.ID); rerr == nil {
				key = revealed
			} else {
				return RelayKeyTestResult{OK: false, Message: "无法取回明文 Key：" + scrubRelaySecret(rerr.Error(), key)}
			}
		}
	}
	if isOneAPIFamily(site.Kind) {
		key = normalizeSKKey(key)
	}
	if key == "" {
		return RelayKeyTestResult{OK: false, Message: "API Key 不能为空"}
	}

	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	model := strings.TrimSpace(req.Model)
	if platform == "" && model != "" {
		platform = inferModelPlatform(model)
	}
	if platform == "" {
		platform = "openai"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var httpReq *http.Request
	var err error
	if req.Deep && model != "" {
		switch platform {
		case "anthropic":
			body, _ := json.Marshal(map[string]any{
				"model":      model,
				"max_tokens": 1,
				"messages":   []map[string]string{{"role": "user", "content": "hi"}},
			})
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, site.BaseURL+"/v1/messages", bytes.NewReader(body))
			if err == nil {
				httpReq.Header.Set("Content-Type", "application/json")
				httpReq.Header.Set("x-api-key", key)
				httpReq.Header.Set("anthropic-version", "2023-06-01")
			}
		case "gemini":
			body, _ := json.Marshal(map[string]any{
				"contents":         []map[string]any{{"parts": []map[string]string{{"text": "hi"}}}},
				"generationConfig": map[string]int{"maxOutputTokens": 1},
			})
			ep := fmt.Sprintf("%s/v1beta/models/%s:generateContent?key=%s", site.BaseURL, url.PathEscape(model), url.QueryEscape(key))
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(body))
			if err == nil {
				httpReq.Header.Set("Content-Type", "application/json")
			}
		default:
			body, _ := json.Marshal(map[string]any{
				"model":      model,
				"max_tokens": 1,
				"messages":   []map[string]string{{"role": "user", "content": "hi"}},
			})
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodPost, site.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
			if err == nil {
				httpReq.Header.Set("Content-Type", "application/json")
				httpReq.Header.Set("Authorization", "Bearer "+key)
			}
		}
	} else {
		switch platform {
		case "anthropic":
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, site.BaseURL+"/v1/models", nil)
			if err == nil {
				httpReq.Header.Set("x-api-key", key)
				httpReq.Header.Set("anthropic-version", "2023-06-01")
			}
		case "gemini":
			ep := fmt.Sprintf("%s/v1beta/models?key=%s", site.BaseURL, url.QueryEscape(key))
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
		default:
			httpReq, err = http.NewRequestWithContext(ctx, http.MethodGet, site.BaseURL+"/v1/models", nil)
			if err == nil {
				httpReq.Header.Set("Authorization", "Bearer "+key)
			}
		}
	}
	if err != nil {
		return RelayKeyTestResult{OK: false, Model: model, Message: "构建测活请求失败"}
	}

	start := time.Now()
	resp, err := relayHTTPClient.Do(httpReq)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		return RelayKeyTestResult{
			OK:        false,
			LatencyMs: ms,
			Model:     model,
			Message:   scrubRelaySecret(err.Error(), key),
		}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		msg := fmt.Sprintf("连通正常（HTTP %d）", resp.StatusCode)
		if req.Deep && model != "" {
			msg = fmt.Sprintf("模型 %s 调用正常", model)
		}
		return RelayKeyTestResult{
			OK:        true,
			Status:    resp.StatusCode,
			LatencyMs: ms,
			Model:     model,
			Message:   msg,
		}
	}
	snippet := strings.TrimSpace(string(body))
	var apiErr struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &apiErr) == nil {
		if apiErr.Error.Message != "" {
			snippet = apiErr.Error.Message
		} else if apiErr.Message != "" {
			snippet = apiErr.Message
		}
	}
	msg := fmt.Sprintf("HTTP %d", resp.StatusCode)
	if snippet != "" {
		msg += ": " + scrubRelaySecret(snippet, key)
	}
	return RelayKeyTestResult{
		OK:        false,
		Status:    resp.StatusCode,
		LatencyMs: ms,
		Model:     model,
		Message:   msg,
	}
}

func exportRelaySites() RelaySiteExportBundle {
	sites := listRelaySites()
	items := make([]RelaySiteExportItem, 0, len(sites))
	for _, s := range sites {
		items = append(items, RelaySiteExportItem{
			Name:             s.Name,
			BaseURL:          s.BaseURL,
			Kind:             s.Kind,
			QuotaPerUnit:     s.QuotaPerUnit,
			AuthHeader:       s.AuthHeader,
			RechargeURL:      s.RechargeURL,
			CheckinSupported: s.CheckinSupported,
			Pinned:           s.Pinned,
			SortOrder:        s.SortOrder,
			AutoCheckin:      s.AutoCheckin,
		})
	}
	return RelaySiteExportBundle{
		Version:    1,
		ExportedAt: time.Now().Format(time.RFC3339),
		Sites:      items,
	}
}

func importRelaySites(bundle RelaySiteExportBundle, overwrite bool) RelaySiteImportResult {
	res := RelaySiteImportResult{}
	existingByOrigin := make(map[string]RelaySite)
	for _, s := range listRelaySites() {
		existingByOrigin[relayOriginOf(s.BaseURL)] = s
	}
	for _, item := range bundle.Sites {
		base, err := normalizeRelayBaseURL(item.BaseURL)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", item.BaseURL, err))
			continue
		}
		kind := normalizeRelayKind(string(item.Kind))
		if kind == RelayKindUnknown {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: 未知面板类型 %q", base, item.Kind))
			continue
		}
		origin := relayOriginOf(base)
		if ex, exists := existingByOrigin[origin]; exists {
			if !overwrite {
				res.Skipped++
				continue
			}
			ex.Name = strings.TrimSpace(item.Name)
			ex.Kind = kind
			ex.QuotaPerUnit = item.QuotaPerUnit
			ex.AuthHeader = item.AuthHeader
			ex.RechargeURL = item.RechargeURL
			ex.CheckinSupported = item.CheckinSupported
			ex.Pinned = item.Pinned
			ex.AutoCheckin = item.AutoCheckin
			if saved, serr := saveRelaySite(ex); serr != nil {
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", base, serr))
			} else {
				existingByOrigin[origin] = saved
				res.Updated++
			}
			continue
		}
		saved, serr := saveRelaySite(RelaySite{
			Name:             item.Name,
			BaseURL:          base,
			Kind:             kind,
			QuotaPerUnit:     item.QuotaPerUnit,
			AuthHeader:       item.AuthHeader,
			RechargeURL:      item.RechargeURL,
			CheckinSupported: item.CheckinSupported,
			Pinned:           item.Pinned,
			SortOrder:        item.SortOrder,
			AutoCheckin:      item.AutoCheckin,
		})
		if serr != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", base, serr))
		} else {
			existingByOrigin[origin] = saved
			res.Added++
		}
	}
	res.Sites = listRelaySites()
	return res
}
