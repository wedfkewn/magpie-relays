package gui

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const relayCallbackPrefix = "/__magpie_relay_login/"

func newRelayAttemptPath() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return relayCallbackPrefix + hex.EncodeToString(b[:]), nil
}

type relayCallbackPayload struct {
	Token       string
	UserID      string
	CookieReady bool
	Diag        string
	Matched     bool
}

func parseRelayCallbackURI(rawURI, expectedBaseURL, expectedPath string) relayCallbackPayload {
	if rawURI == "" || expectedBaseURL == "" || expectedPath == "" {
		return relayCallbackPayload{}
	}
	u, err := url.Parse(rawURI)
	if err != nil {
		return relayCallbackPayload{}
	}
	base, err := url.Parse(expectedBaseURL)
	if err != nil {
		return relayCallbackPayload{}
	}
	if !strings.EqualFold(u.Scheme, base.Scheme) || u.User != nil {
		return relayCallbackPayload{}
	}
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		return relayCallbackPayload{}
	}
	defPort := "443"
	if strings.EqualFold(base.Scheme, "http") {
		defPort = "80"
	}
	uPort := u.Port()
	if uPort == "" {
		uPort = defPort
	}
	bPort := base.Port()
	if bPort == "" {
		bPort = defPort
	}
	if uPort != bPort || u.Path != expectedPath {
		return relayCallbackPayload{}
	}

	out := relayCallbackPayload{Matched: true}
	if frag := u.EscapedFragment(); frag != "" {
		if q, err := url.ParseQuery(frag); err == nil {
			tok := strings.TrimSpace(q.Get("token"))
			if tok != "" && len(tok) <= 16384 {
				out.Token = tok
			}
			uid := strings.TrimSpace(q.Get("userId"))
			if len(uid) <= 64 {
				out.UserID = uid
			}
			if q.Get("cookieReady") == "1" {
				out.CookieReady = true
			}
			d := strings.TrimSpace(q.Get("diag"))
			if len(d) > 512 {
				d = d[:512]
			}
			out.Diag = d
		}
	}
	return out
}

func formatRelayDiagMessage(diag string) string {
	vals, err := url.ParseQuery(strings.ReplaceAll(diag, ";", "&"))
	if err != nil {
		return "弹窗内暂未检测到已登录会话，请先在弹窗中完成登录"
	}
	path := vals.Get("path")
	status := vals.Get("status")
	switch {
	case path == "" && status == "":
		return "弹窗内暂未检测到已登录会话，请先在弹窗中完成登录"
	case status == "401" || status == "403":
		return fmt.Sprintf("弹窗内暂未登录或登录已过期（页面 %s，状态 %s），请先完成登录", path, status)
	case status != "":
		return fmt.Sprintf("弹窗内未检测到有效登录态（页面 %s，状态 %s），请完成登录后重试", path, status)
	default:
		return fmt.Sprintf("弹窗内未检测到有效登录态（页面 %s），请完成登录后重试", path)
	}
}

func isRelayRechargeNavigation(rawURI string) bool {
	if rawURI == "about:blank" {
		return true
	}
	u, err := url.Parse(rawURI)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return false
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || host == "localhost" {
		return false
	}
	return true
}

func isRelayPaymentResult(rawURI, baseURL string) bool {
	u, err := url.Parse(rawURI)
	if err != nil {
		return false
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, base.Scheme) || u.User != nil {
		return false
	}
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		return false
	}
	port := u.Port()
	if port != "" && port != "443" && port != "80" {
		return false
	}
	return u.Path == "/payment/result" || strings.HasPrefix(u.Path, "/topup/result")
}

func relayLoginInitJS(site RelaySite, callbackPath string) string {
	if isOneAPIFamily(site.Kind) {
		return oneAPILoginInitJS(site.BaseURL, callbackPath)
	}
	return sub2APILoginInitJS(site.BaseURL, callbackPath)
}

func relayLoginConfirmJS(site RelaySite, callbackPath string) string {
	if isOneAPIFamily(site.Kind) {
		return oneAPILoginConfirmJS(site.BaseURL, callbackPath)
	}
	return sub2APILoginConfirmJS(site.BaseURL, callbackPath)
}

func sub2APILoginInitJS(origin, callbackPath string) string {
	cbJSON, _ := json.Marshal(callbackPath)
	originJSON, _ := json.Marshal(origin)
	return `(() => {
  if (window.top !== window || location.origin !== ` + string(originJSON) + `) return;
  const cb = ` + string(cbJSON) + `;
  const st = window.__magpieRelay = window.__magpieRelay || {
    reported: false,
    pendingToken: undefined,
    timer: undefined,
    nonAuthTicks: 0,
    hooked: false,
    origFetch: window.fetch.bind(window),
    cb,
  };
  st.cb = cb;

  function isExpiredJWT(tok) {
    try {
      const parts = tok.split('.');
      if (parts.length !== 3) return false;
      const b64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
      const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
      const payload = JSON.parse(atob(padded));
      return typeof payload.exp === 'number' && payload.exp * 1000 <= Date.now();
    } catch { return false; }
  }
  function isAuthPath(pathname) {
    return /^\/(?:login(?:\/.*)?|register(?:\/.*)?|forgot-password(?:\/.*)?)\/?$/i.test(pathname);
  }
  function sendToken(tok) {
    const t = typeof tok === 'string' ? tok.trim() : '';
    if (st.reported || !t || isExpiredJWT(t)) return false;
    st.reported = true;
    if (st.timer !== undefined) {
      clearTimeout(st.timer);
      st.timer = undefined;
    }
    location.replace(st.cb + '#' + new URLSearchParams({ token: t }));
    return true;
  }
  function reportAfterReturn() {
    if (st.reported || !st.pendingToken) {
      st.timer = undefined;
      return;
    }
    if (!isAuthPath(location.pathname)) {
      if (localStorage.getItem('auth_user') || st.nonAuthTicks >= 15) {
        const t = st.pendingToken;
        st.pendingToken = undefined;
        st.timer = undefined;
        sendToken(t);
        return;
      }
      st.nonAuthTicks += 1;
    } else {
      st.nonAuthTicks = 0;
    }
    st.timer = setTimeout(reportAfterReturn, 150);
  }
  function isLoginResponse(address) {
    try {
      const url = new URL(address, location.href);
      return url.origin === location.origin && /^\/api\/v1\/auth\/(?:login(?:\/2fa)?|refresh)\/?$/.test(url.pathname);
    } catch { return false; }
  }
  function finish(body) {
    const token = body && body.data && body.data.access_token;
    const t = typeof token === 'string' ? token.trim() : '';
    if (st.reported || !t || isExpiredJWT(t)) return;
    const waiting = st.pendingToken !== undefined;
    st.pendingToken = t;
    if (!waiting) reportAfterReturn();
  }

  st.isExpiredJWT = isExpiredJWT;
  st.sendToken = sendToken;
  st.finish = finish;

  if (st.hooked) return;
  st.hooked = true;

  const origFetch = st.origFetch;
  window.fetch = async (...args) => {
    const reqURL = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
    const response = await origFetch(...args);
    if (response.ok && isLoginResponse(response.url || reqURL)) {
      response.clone().json().then(finish).catch(() => {});
    }
    return response;
  };

  const origOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url, ...rest) {
    try { this.__magpieRelayURL = String(url || ''); } catch {}
    return origOpen.call(this, method, url, ...rest);
  };
  const origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function (...args) {
    this.addEventListener('load', () => {
      if (this.status < 200 || this.status >= 300) return;
      if (!isLoginResponse(this.responseURL || this.__magpieRelayURL)) return;
      try {
        finish(this.responseType === 'json' ? this.response : JSON.parse(this.responseText));
      } catch {}
    }, { once: true });
    return origSend.apply(this, args);
  };
})();`
}

func sub2APILoginConfirmJS(origin, callbackPath string) string {
	cbJSON, _ := json.Marshal(callbackPath)
	originJSON, _ := json.Marshal(origin)
	return `(() => {
  if (window.top !== window || location.origin !== ` + string(originJSON) + `) return;
  const cb = ` + string(cbJSON) + `;
  const st = window.__magpieRelay || { reported: false };
  if (st.reported) return;

  function isExpiredJWT(tok) {
    if (typeof st.isExpiredJWT === 'function') return st.isExpiredJWT(tok);
    try {
      const parts = tok.split('.');
      if (parts.length !== 3) return false;
      const b64 = parts[1].replace(/-/g, '+').replace(/_/g, '/');
      const padded = b64 + '='.repeat((4 - (b64.length % 4)) % 4);
      const payload = JSON.parse(atob(padded));
      return typeof payload.exp === 'number' && payload.exp * 1000 <= Date.now();
    } catch { return false; }
  }
  function sendToken(tok) {
    const t = typeof tok === 'string' ? tok.trim() : '';
    if (!t || isExpiredJWT(t)) return false;
    if (typeof st.sendToken === 'function') return st.sendToken(t);
    st.reported = true;
    location.replace(cb + '#' + new URLSearchParams({ token: t }));
    return true;
  }
  function sendDiag(status) {
    if (st.reported) return;
    const auth = localStorage.getItem('auth_user') ? '1' : '0';
    const d = new URLSearchParams({ path: location.pathname, auth, status: String(status) }).toString();
    location.replace(cb + '#' + new URLSearchParams({ diag: d }));
  }
  function findTokenInStorage(store) {
    try {
      for (let i = 0; i < store.length; i++) {
        const v = store.getItem(store.key(i));
        if (!v) continue;
        const t = v.trim();
        if (/^eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(t) && !isExpiredJWT(t)) return t;
        if (t.startsWith('{')) {
          try {
            const o = JSON.parse(t);
            const c = o.access_token || o.token || (o.data && o.data.access_token);
            if (typeof c === 'string' && c.trim() && !isExpiredJWT(c.trim())) return c.trim();
          } catch {}
        }
      }
    } catch {}
    return '';
  }

  if (st.pendingToken && sendToken(st.pendingToken)) return;
  const found = findTokenInStorage(localStorage) || findTokenInStorage(sessionStorage);
  if (found && sendToken(found)) return;

  const f = typeof st.origFetch === 'function' ? st.origFetch : window.fetch.bind(window);
  f('/api/v1/auth/refresh', { method: 'POST', credentials: 'include' })
    .then(async (r) => {
      if (!r.ok) {
        sendDiag(r.status);
        return;
      }
      const b = await r.json().catch(() => null);
      const tok = b && b.data && b.data.access_token;
      if (!sendToken(tok)) sendDiag('ok-no-token');
    })
    .catch(() => sendDiag('fetch-error'));
})();`
}

// One API family init script: NEVER calls GET /api/user/token (which resets existing tokens on some versions).
// Instead verifies cookie login via /api/user/self and signals cookieReady=1 + userId so Go exports WebKit cookies.
func oneAPILoginInitJS(origin, callbackPath string) string {
	cbJSON, _ := json.Marshal(callbackPath)
	originJSON, _ := json.Marshal(origin)
	return `(() => {
  if (window.top !== window || location.origin !== ` + string(originJSON) + `) return;
  const cb = ` + string(cbJSON) + `;
  const st = window.__magpieRelay = window.__magpieRelay || {
    reported: false,
    pendingUserId: '',
    pendingToken: '',
    timer: undefined,
    hooked: false,
    origFetch: window.fetch.bind(window),
    cb,
  };
  st.cb = cb;

  function isAuthPath(pathname) {
    return /^\/(?:login|register|reset|oauth)(?:\/.*)?$/i.test(pathname);
  }
  function extractUser(obj) {
    const d = (obj && obj.data) || obj;
    if (!d || typeof d !== 'object') return;
    if (d.id !== undefined && d.id !== null) st.pendingUserId = String(d.id);
    if (typeof d.access_token === 'string' && d.access_token.trim()) st.pendingToken = d.access_token.trim();
  }
  function sendReady() {
    if (st.reported) return;
    st.reported = true;
    if (st.timer !== undefined) {
      clearTimeout(st.timer);
      st.timer = undefined;
    }
    const params = { cookieReady: '1' };
    if (st.pendingUserId) params.userId = st.pendingUserId;
    if (st.pendingToken) params.token = st.pendingToken;
    location.replace(st.cb + '#' + new URLSearchParams(params));
  }
  function readStoredUser() {
    try {
      const raw = localStorage.getItem('user');
      if (raw && raw.startsWith('{')) extractUser(JSON.parse(raw));
    } catch {}
  }
  function watchAfterLogin() {
    if (st.reported) return;
    readStoredUser();
    if (!isAuthPath(location.pathname) && st.pendingUserId) {
      sendReady();
      return;
    }
    st.timer = setTimeout(watchAfterLogin, 250);
  }
  function isUserEndpoint(address) {
    try {
      const url = new URL(address, location.href);
      return url.origin === location.origin && /^\/api\/(?:user\/(?:login|self)|oauth\/)/.test(url.pathname);
    } catch { return false; }
  }
  function onBody(body) {
    if (!body || body.success === false) return;
    extractUser(body);
    if (st.pendingUserId && !st.reported && !st.timer) watchAfterLogin();
  }

  st.sendReady = sendReady;
  st.readStoredUser = readStoredUser;

  if (st.hooked) return;
  st.hooked = true;

  const origFetch = st.origFetch;
  window.fetch = async (...args) => {
    const reqURL = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
    const response = await origFetch(...args);
    if (response.ok && isUserEndpoint(response.url || reqURL)) {
      response.clone().json().then(onBody).catch(() => {});
    }
    return response;
  };
  const origOpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url, ...rest) {
    try { this.__magpieRelayURL = String(url || ''); } catch {}
    return origOpen.call(this, method, url, ...rest);
  };
  const origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function (...args) {
    this.addEventListener('load', () => {
      if (this.status < 200 || this.status >= 300) return;
      if (!isUserEndpoint(this.responseURL || this.__magpieRelayURL)) return;
      try {
        onBody(this.responseType === 'json' ? this.response : JSON.parse(this.responseText));
      } catch {}
    }, { once: true });
    return origSend.apply(this, args);
  };
})();`
}

func oneAPILoginConfirmJS(origin, callbackPath string) string {
	cbJSON, _ := json.Marshal(callbackPath)
	originJSON, _ := json.Marshal(origin)
	return `(() => {
  if (window.top !== window || location.origin !== ` + string(originJSON) + `) return;
  const cb = ` + string(cbJSON) + `;
  const st = window.__magpieRelay || { reported: false };
  if (st.reported) return;
  function sendDiag(status) {
    const d = new URLSearchParams({ path: location.pathname, status: String(status) }).toString();
    location.replace(cb + '#' + new URLSearchParams({ diag: d }));
  }
  const f = typeof st.origFetch === 'function' ? st.origFetch : window.fetch.bind(window);
  f('/api/user/self', { method: 'GET', credentials: 'include' })
    .then(async (r) => {
      if (!r.ok) {
        sendDiag(r.status);
        return;
      }
      const b = await r.json().catch(() => null);
      if (!b || b.success === false || !b.data) {
        sendDiag('not-logged-in');
        return;
      }
      const params = { cookieReady: '1' };
      if (b.data.id !== undefined && b.data.id !== null) params.userId = String(b.data.id);
      if (typeof b.data.access_token === 'string' && b.data.access_token.trim()) params.token = b.data.access_token.trim();
      st.reported = true;
      location.replace(cb + '#' + new URLSearchParams(params));
    })
    .catch(() => sendDiag('fetch-error'));
})();`
}
