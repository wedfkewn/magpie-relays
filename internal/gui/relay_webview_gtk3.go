//go:build linux && cgo && gtk3 && !nogui

package gui

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <libsoup/soup.h>

extern int magpieRelayDecidePolicy(unsigned int id, char *uri);
extern void magpieRelayWebViewGone(unsigned int id);
extern void magpieRelayCookiesReady(unsigned int id, char *cookies);
extern int magpieRelayRechargeDecide(char *uri);
extern void magpieRelayRechargeURI(unsigned int id, char *uri);

static GtkWidget *relay_find_webview(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return w;
	if (!GTK_IS_CONTAINER(w)) return NULL;
	GList *kids = gtk_container_get_children(GTK_CONTAINER(w));
	GtkWidget *found = NULL;
	for (GList *l = kids; l != NULL && found == NULL; l = l->next) {
		found = relay_find_webview(GTK_WIDGET(l->data));
	}
	g_list_free(kids);
	return found;
}

static gboolean relay_on_decide_policy(WebKitWebView *wv, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer id) {
	(void)wv;
	if (type != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) return FALSE;
	WebKitNavigationPolicyDecision *nav = WEBKIT_NAVIGATION_POLICY_DECISION(decision);
	WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(nav);
	if (action == NULL) return FALSE;
	WebKitURIRequest *req = webkit_navigation_action_get_request(action);
	if (req == NULL) return FALSE;
	const gchar *uri = webkit_uri_request_get_uri(req);
	if (uri == NULL) return FALSE;
	if (magpieRelayDecidePolicy(GPOINTER_TO_UINT(id), (char *)uri)) {
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}
	return FALSE;
}

static void relay_on_webview_destroy(GtkWidget *wv, gpointer id) {
	(void)wv;
	magpieRelayWebViewGone(GPOINTER_TO_UINT(id));
}

static int relay_install_login(void *w, guint id, const char *script, const char *login_url) {
	GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
	if (wv == NULL) return 0;
	WebKitUserContentManager *mgr = webkit_web_view_get_user_content_manager(WEBKIT_WEB_VIEW(wv));
	if (mgr == NULL) return 0;
	if (g_object_get_data(G_OBJECT(wv), "magpie-relay-login") == NULL) {
		g_object_set_data(G_OBJECT(wv), "magpie-relay-login", wv);
		WebKitUserScript *us = webkit_user_script_new(
			script,
			WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
			WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START,
			NULL,
			NULL
		);
		webkit_user_content_manager_add_script(mgr, us);
		webkit_user_script_unref(us);
		g_signal_connect(wv, "decide-policy", G_CALLBACK(relay_on_decide_policy), GUINT_TO_POINTER(id));
		g_signal_connect(wv, "destroy", G_CALLBACK(relay_on_webview_destroy), GUINT_TO_POINTER(id));
	}
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(wv), login_url);
	return 1;
}

static void relay_on_cookies_got(GObject *source, GAsyncResult *res, gpointer id_ptr) {
	WebKitCookieManager *cm = WEBKIT_COOKIE_MANAGER(source);
	GError *err = NULL;
	GList *cookies = webkit_cookie_manager_get_cookies_finish(cm, res, &err);
	if (err != NULL) {
		g_error_free(err);
		magpieRelayCookiesReady(GPOINTER_TO_UINT(id_ptr), "");
		return;
	}
	GString *buf = g_string_new("");
	for (GList *l = cookies; l != NULL; l = l->next) {
		SoupCookie *c = (SoupCookie *)l->data;
		const char *nm = soup_cookie_get_name(c);
		const char *vl = soup_cookie_get_value(c);
		if (nm != NULL && vl != NULL) {
			if (buf->len > 0) g_string_append(buf, "; ");
			g_string_append(buf, nm);
			g_string_append_c(buf, '=');
			g_string_append(buf, vl);
		}
	}
	g_list_free_full(cookies, (GDestroyNotify)soup_cookie_free);
	magpieRelayCookiesReady(GPOINTER_TO_UINT(id_ptr), buf->str);
	g_string_free(buf, TRUE);
}

static int relay_export_cookies(void *w, guint id, const char *uri) {
	GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
	if (wv == NULL) return 0;
	WebKitWebsiteDataManager *dm = webkit_web_view_get_website_data_manager(WEBKIT_WEB_VIEW(wv));
	if (dm == NULL) return 0;
	WebKitCookieManager *cm = webkit_website_data_manager_get_cookie_manager(dm);
	if (cm == NULL) return 0;
	webkit_cookie_manager_get_cookies(cm, uri, NULL, relay_on_cookies_got, GUINT_TO_POINTER(id));
	return 1;
}

static gboolean relay_recharge_on_decide_policy(WebKitWebView *wv, WebKitPolicyDecision *decision, WebKitPolicyDecisionType type, gpointer user_data) {
	(void)wv;
	(void)user_data;
	if (type != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION) return FALSE;
	WebKitNavigationPolicyDecision *nav = WEBKIT_NAVIGATION_POLICY_DECISION(decision);
	WebKitNavigationAction *action = webkit_navigation_policy_decision_get_navigation_action(nav);
	if (action == NULL) return FALSE;
	WebKitURIRequest *req = webkit_navigation_action_get_request(action);
	if (req == NULL) return FALSE;
	const gchar *uri = webkit_uri_request_get_uri(req);
	if (uri == NULL) return FALSE;
	if (!magpieRelayRechargeDecide((char *)uri)) {
		webkit_policy_decision_ignore(decision);
		return TRUE;
	}
	return FALSE;
}

static GtkWidget *relay_recharge_on_create(WebKitWebView *wv, WebKitNavigationAction *action, gpointer user_data) {
	(void)user_data;
	if (action != NULL) {
		WebKitURIRequest *req = webkit_navigation_action_get_request(action);
		if (req != NULL) {
			const gchar *uri = webkit_uri_request_get_uri(req);
			if (uri != NULL && magpieRelayRechargeDecide((char *)uri)) {
				webkit_web_view_load_uri(wv, uri);
			}
		}
	}
	return NULL;
}

static int relay_install_recharge(void *w, const char *recharge_url) {
	GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
	if (wv == NULL) return 0;
	if (g_object_get_data(G_OBJECT(wv), "magpie-relay-recharge") == NULL) {
		g_object_set_data(G_OBJECT(wv), "magpie-relay-recharge", wv);
		g_signal_connect(wv, "decide-policy", G_CALLBACK(relay_recharge_on_decide_policy), NULL);
		g_signal_connect(wv, "create", G_CALLBACK(relay_recharge_on_create), NULL);
	}
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(wv), recharge_url);
	return 1;
}

static int relay_poll_recharge_uri(void *w, guint id) {
	GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
	if (wv == NULL) return 0;
	const gchar *uri = webkit_web_view_get_uri(WEBKIT_WEB_VIEW(wv));
	if (uri != NULL) {
		magpieRelayRechargeURI(id, (char *)uri);
	}
	return 1;
}

static int relay_eval_default_world(void *w, const char *js) {
	GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
	if (wv == NULL) return 0;
	webkit_web_view_evaluate_javascript(WEBKIT_WEB_VIEW(wv), js, -1, NULL, NULL, NULL, NULL, NULL);
	return 1;
}

typedef struct {
	WebKitWebsiteDataTypes types;
	char *host;
} RelayClearCtx;

static gboolean relay_domain_matches(const char *name, const char *host) {
	if (name == NULL || host == NULL || host[0] == '\0') return FALSE;
	gchar *low = g_ascii_strdown(name, -1);
	gchar *target = g_ascii_strdown(host, -1);
	gchar *suffix = g_strdup_printf(".%s", target);
	gboolean match = g_strcmp0(low, target) == 0 || g_str_has_suffix(low, suffix);
	g_free(suffix);
	g_free(target);
	g_free(low);
	return match;
}

static void relay_on_data_removed(GObject *source, GAsyncResult *res, gpointer user_data) {
	(void)user_data;
	GError *err = NULL;
	webkit_website_data_manager_remove_finish(WEBKIT_WEBSITE_DATA_MANAGER(source), res, &err);
	if (err != NULL) g_error_free(err);
}

static void relay_on_data_fetched(GObject *source, GAsyncResult *res, gpointer user_data) {
	RelayClearCtx *ctx = (RelayClearCtx *)user_data;
	WebKitWebsiteDataManager *mgr = WEBKIT_WEBSITE_DATA_MANAGER(source);
	GError *err = NULL;
	GList *items = webkit_website_data_manager_fetch_finish(mgr, res, &err);
	if (err == NULL) {
		GList *to_remove = NULL;
		GList *unused = NULL;
		for (GList *l = items; l != NULL; l = l->next) {
			WebKitWebsiteData *d = (WebKitWebsiteData *)l->data;
			if (relay_domain_matches(webkit_website_data_get_name(d), ctx->host)) {
				to_remove = g_list_prepend(to_remove, d);
			} else {
				unused = g_list_prepend(unused, d);
			}
		}
		g_list_free(items);
		g_list_free_full(unused, (GDestroyNotify)webkit_website_data_unref);
		if (to_remove != NULL) {
			webkit_website_data_manager_remove(mgr, ctx->types, to_remove, NULL, relay_on_data_removed, NULL);
			g_list_free_full(to_remove, (GDestroyNotify)webkit_website_data_unref);
		}
	} else {
		g_error_free(err);
	}
	g_free(ctx->host);
	g_free(ctx);
}

static int relay_clear_site_data(void *w, const char *host) {
	if (host == NULL || host[0] == '\0') return 0;
	WebKitWebsiteDataManager *mgr = NULL;
	if (w != NULL) {
		GtkWidget *wv = relay_find_webview(GTK_WIDGET(w));
		if (wv != NULL) {
			mgr = webkit_web_view_get_website_data_manager(WEBKIT_WEB_VIEW(wv));
		}
	}
	if (mgr == NULL) {
		WebKitWebContext *ctx = webkit_web_context_get_default();
		if (ctx != NULL) mgr = webkit_web_context_get_website_data_manager(ctx);
	}
	if (mgr == NULL) return 0;
	RelayClearCtx *ctx = g_new0(RelayClearCtx, 1);
	ctx->types = (WebKitWebsiteDataTypes)(
		WEBKIT_WEBSITE_DATA_COOKIES |
		WEBKIT_WEBSITE_DATA_LOCAL_STORAGE |
		WEBKIT_WEBSITE_DATA_SESSION_STORAGE |
		WEBKIT_WEBSITE_DATA_INDEXEDDB_DATABASES |
		WEBKIT_WEBSITE_DATA_DOM_CACHE
	);
	ctx->host = g_strdup(host);
	webkit_website_data_manager_fetch(mgr, ctx->types, NULL, relay_on_data_fetched, ctx);
	return 1;
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type relayLoginSession struct {
	mu           sync.Mutex
	host         *host
	win          *application.WebviewWindow
	site         RelaySite
	attemptPath  string
	pendingToken string
	pendingUID   string
	handled      bool
}

type relayRechargeSession struct {
	mu       sync.Mutex
	host     *host
	win      *application.WebviewWindow
	site     RelaySite
	onResult bool
}

var (
	relayLoginMu       sync.Mutex
	relayLoginWin      *application.WebviewWindow
	relayLoginSiteID   string
	relayLoginPath     string
	relayLoginSessions sync.Map // uint -> *relayLoginSession

	relayRechargeMu       sync.Mutex
	relayRechargeWin      *application.WebviewWindow
	relayRechargeSiteID   string
	relayRechargeStop     chan struct{}
	relayRechargeSessions sync.Map // uint -> *relayRechargeSession
)

func evalRelayDefaultWorld(win *application.WebviewWindow, js string) bool {
	if win == nil {
		return false
	}
	p := win.NativeWindow()
	if p == nil {
		return false
	}
	cJS := C.CString(js)
	defer C.free(unsafe.Pointer(cJS))
	return C.relay_eval_default_world(p, cJS) != 0
}

func notifyRelayMain(h *host, js string) {
	if h == nil || h.main == nil {
		return
	}
	if !evalRelayDefaultWorld(h.main, js) {
		h.main.ExecJS(js)
	}
}

func notifyRelayMainDiag(h *host, siteID, msg string) {
	siteJSON, _ := json.Marshal(siteID)
	msgJSON, _ := json.Marshal(msg)
	application.InvokeAsync(func() {
		notifyRelayMain(h, "window.relayOnLoginDiag && window.relayOnLoginDiag("+string(siteJSON)+","+string(msgJSON)+");")
	})
}

func finishRelayLoginSave(h *host, site RelaySite, auth RelayAuth) {
	go func() {
		if err := saveRelayAuth(site.ID, auth); err != nil {
			log.Printf("relay[%s]: save auth failed: %v", site.ID, err)
			notifyRelayMainDiag(h, site.ID, "保存登录凭证失败："+err.Error())
			return
		}
		log.Printf("relay[%s]: auth saved via webview (mode=%s)", site.ID, auth.mode())
		closeRelayLoginWindow(h, site.ID)
	}()
}

func handleRelayCookiesReady(id uint, cookies string) {
	v, ok := relayLoginSessions.Load(id)
	if !ok {
		return
	}
	sess := v.(*relayLoginSession)
	sess.mu.Lock()
	h := sess.host
	site := sess.site
	tok := sess.pendingToken
	uid := sess.pendingUID
	sess.mu.Unlock()

	auth := RelayAuth{
		Token:   tok,
		Cookies: strings.TrimSpace(cookies),
		UserID:  uid,
	}
	if !auth.hasCred() {
		sess.mu.Lock()
		sess.handled = false
		sess.mu.Unlock()
		notifyRelayMainDiag(h, site.ID, "未获取到站点 Cookie 或 Token，请确认已在弹窗中完成登录")
		return
	}
	finishRelayLoginSave(h, site, auth)
}

func handleRelayDecidePolicy(id uint, rawURI string) bool {
	v, ok := relayLoginSessions.Load(id)
	if !ok {
		return false
	}
	sess := v.(*relayLoginSession)
	payload := parseRelayCallbackURI(rawURI, sess.site.BaseURL, sess.attemptPath)
	if !payload.Matched {
		return false
	}

	if payload.CookieReady {
		sess.mu.Lock()
		if sess.handled {
			sess.mu.Unlock()
			return true
		}
		sess.handled = true
		sess.pendingToken = payload.Token
		sess.pendingUID = payload.UserID
		win := sess.win
		site := sess.site
		h := sess.host
		sess.mu.Unlock()

		// Export cookies on the main thread after decide-policy returns.
		application.InvokeAsync(func() {
			wp := win.NativeWindow()
			if wp == nil {
				handleRelayCookiesReady(id, "")
				return
			}
			cURI := C.CString(site.BaseURL + "/")
			ok := C.relay_export_cookies(wp, C.guint(id), cURI)
			C.free(unsafe.Pointer(cURI))
			if ok == 0 {
				if payload.Token != "" {
					finishRelayLoginSave(h, site, RelayAuth{Token: payload.Token, UserID: payload.UserID})
				} else {
					handleRelayCookiesReady(id, "")
				}
			}
		})
		return true
	}

	if payload.Token != "" {
		sess.mu.Lock()
		if sess.handled {
			sess.mu.Unlock()
			return true
		}
		sess.handled = true
		h := sess.host
		site := sess.site
		sess.mu.Unlock()

		finishRelayLoginSave(h, site, RelayAuth{Token: payload.Token, UserID: payload.UserID})
		return true
	}

	if payload.Diag != "" {
		log.Printf("relay[%s]: login confirm diag: %s", sess.site.ID, payload.Diag)
		notifyRelayMainDiag(sess.host, sess.site.ID, formatRelayDiagMessage(payload.Diag))
	}
	return true
}

func handleRelayRechargeURI(id uint, rawURI string) {
	v, ok := relayRechargeSessions.Load(id)
	if !ok {
		return
	}
	sess := v.(*relayRechargeSession)
	result := isRelayPaymentResult(rawURI, sess.site.BaseURL)
	sess.mu.Lock()
	trigger := result && !sess.onResult
	sess.onResult = result
	h := sess.host
	siteID := sess.site.ID
	sess.mu.Unlock()
	if trigger {
		log.Printf("relay[%s]: recharge reached payment/result, refreshing balance", siteID)
		siteJSON, _ := json.Marshal(siteID)
		application.InvokeAsync(func() {
			notifyRelayMain(h, "window.relayOnBalanceRefresh && window.relayOnBalanceRefresh("+string(siteJSON)+");")
		})
	}
}

func openRelayLoginWindow(w Windows, site RelaySite) error {
	h, ok := w.(*host)
	if !ok || h == nil || h.app == nil {
		return errors.New("桌面窗口不可用，请使用粘贴 Token 登录")
	}
	attemptPath, err := newRelayAttemptPath()
	if err != nil {
		return err
	}
	loginURL := site.BaseURL + "/login"

	var openErr error
	application.InvokeSync(func() {
		relayLoginMu.Lock()
		if relayLoginWin != nil && relayLoginSiteID == site.ID {
			win := relayLoginWin
			relayLoginMu.Unlock()
			showHere(win, true)
			return
		}
		oldWin := relayLoginWin
		relayLoginWin = nil
		relayLoginSiteID = ""
		relayLoginPath = ""
		relayLoginMu.Unlock()

		if oldWin != nil {
			relayLoginSessions.Delete(oldWin.ID())
			oldWin.Close()
		}

		win := h.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:      "relay-login",
			Title:     site.Name + " 登录",
			URL:       "about:blank",
			Width:     520,
			Height:    640,
			MinWidth:  400,
			MinHeight: 480,
			Hidden:    true,
		})
		p := win.NativeWindow()
		if p == nil {
			win.Close()
			openErr = errors.New("无法初始化登录窗口")
			return
		}

		sess := &relayLoginSession{
			host:        h,
			win:         win,
			site:        site,
			attemptPath: attemptPath,
		}
		relayLoginSessions.Store(win.ID(), sess)

		relayLoginMu.Lock()
		relayLoginWin = win
		relayLoginSiteID = site.ID
		relayLoginPath = attemptPath
		relayLoginMu.Unlock()

		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			relayLoginSessions.Delete(win.ID())
			relayLoginMu.Lock()
			if relayLoginWin == win {
				relayLoginWin = nil
				relayLoginSiteID = ""
				relayLoginPath = ""
			}
			relayLoginMu.Unlock()
		})

		cScript := C.CString(relayLoginInitJS(site, attemptPath))
		cURL := C.CString(loginURL)
		installed := C.relay_install_login(p, C.guint(win.ID()), cScript, cURL)
		C.free(unsafe.Pointer(cScript))
		C.free(unsafe.Pointer(cURL))
		if installed == 0 {
			relayLoginSessions.Delete(win.ID())
			relayLoginMu.Lock()
			if relayLoginWin == win {
				relayLoginWin = nil
				relayLoginSiteID = ""
				relayLoginPath = ""
			}
			relayLoginMu.Unlock()
			win.Close()
			openErr = errors.New("无法注入登录监听脚本")
			return
		}

		log.Printf("relay[%s]: opening login window (%s, document-start + decide-policy)", site.ID, site.Kind)
		showHere(win, true)
	})
	return openErr
}

func confirmRelayLoginWindow(w Windows, site RelaySite) error {
	relayLoginMu.Lock()
	win := relayLoginWin
	curSite := relayLoginSiteID
	attemptPath := relayLoginPath
	relayLoginMu.Unlock()
	if win == nil || attemptPath == "" || curSite != site.ID {
		return errors.New("请先点击「网页登录」并在弹窗中完成登录（不要提前关闭弹窗）")
	}
	js := relayLoginConfirmJS(site, attemptPath)
	var evalErr error
	application.InvokeSync(func() {
		if !evalRelayDefaultWorld(win, js) {
			evalErr = errors.New("无法读取登录窗口状态，请重新打开登录弹窗")
		}
	})
	return evalErr
}

func closeRelayLoginWindowOnly(siteID string) {
	application.InvokeAsync(func() {
		relayLoginMu.Lock()
		win := relayLoginWin
		if win != nil && (siteID == "" || relayLoginSiteID == siteID) {
			relayLoginWin = nil
			relayLoginSiteID = ""
			relayLoginPath = ""
		} else {
			win = nil
		}
		relayLoginMu.Unlock()
		if win != nil {
			relayLoginSessions.Delete(win.ID())
			win.Close()
		}
	})
}

func closeRelayLoginWindow(w Windows, siteID string) {
	h, ok := w.(*host)
	application.InvokeAsync(func() {
		relayLoginMu.Lock()
		win := relayLoginWin
		if win != nil && (siteID == "" || relayLoginSiteID == siteID) {
			relayLoginWin = nil
			relayLoginSiteID = ""
			relayLoginPath = ""
		} else {
			win = nil
		}
		relayLoginMu.Unlock()
		if win != nil {
			relayLoginSessions.Delete(win.ID())
			win.Close()
		}
		if ok && h != nil {
			siteJSON, _ := json.Marshal(siteID)
			notifyRelayMain(h, "window.relayOnLogin && window.relayOnLogin("+string(siteJSON)+");")
		}
	})
}

func openRelayRechargeWindow(w Windows, site RelaySite) error {
	h, ok := w.(*host)
	if !ok || h == nil || h.app == nil {
		return errors.New("桌面窗口不可用")
	}
	target := strings.TrimSpace(site.RechargeURL)
	if target == "" {
		target = defaultRechargeURLFor(site.Kind, site.BaseURL)
	}
	var openErr error
	application.InvokeSync(func() {
		relayRechargeMu.Lock()
		if relayRechargeWin != nil && relayRechargeSiteID == site.ID {
			win := relayRechargeWin
			relayRechargeMu.Unlock()
			showHere(win, true)
			return
		}
		oldWin := relayRechargeWin
		oldStop := relayRechargeStop
		relayRechargeWin = nil
		relayRechargeSiteID = ""
		relayRechargeStop = nil
		relayRechargeMu.Unlock()

		if oldStop != nil {
			close(oldStop)
		}
		if oldWin != nil {
			relayRechargeSessions.Delete(oldWin.ID())
			oldWin.Close()
		}

		win := h.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:      "relay-recharge",
			Title:     site.Name + " 充值",
			URL:       "about:blank",
			Width:     900,
			Height:    680,
			MinWidth:  520,
			MinHeight: 460,
			Hidden:    true,
		})
		p := win.NativeWindow()
		if p == nil {
			win.Close()
			openErr = errors.New("无法初始化充值窗口")
			return
		}
		cURL := C.CString(target)
		installed := C.relay_install_recharge(p, cURL)
		C.free(unsafe.Pointer(cURL))
		if installed == 0 {
			win.Close()
			openErr = errors.New("无法加载充值页面")
			return
		}

		stop := make(chan struct{})
		sess := &relayRechargeSession{host: h, win: win, site: site}
		relayRechargeSessions.Store(win.ID(), sess)

		relayRechargeMu.Lock()
		relayRechargeWin = win
		relayRechargeSiteID = site.ID
		relayRechargeStop = stop
		relayRechargeMu.Unlock()

		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			relayRechargeSessions.Delete(win.ID())
			relayRechargeMu.Lock()
			if relayRechargeWin == win {
				relayRechargeWin = nil
				relayRechargeSiteID = ""
				if relayRechargeStop == stop {
					close(stop)
					relayRechargeStop = nil
				}
			}
			relayRechargeMu.Unlock()
			siteJSON, _ := json.Marshal(site.ID)
			notifyRelayMain(h, "window.relayOnBalanceRefresh && window.relayOnBalanceRefresh("+string(siteJSON)+");")
		})

		go func() {
			t := time.NewTicker(time.Second)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					relayRechargeMu.Lock()
					cur := relayRechargeWin
					relayRechargeMu.Unlock()
					if cur != win {
						return
					}
					application.InvokeAsync(func() {
						relayRechargeMu.Lock()
						stillOpen := relayRechargeWin == win
						relayRechargeMu.Unlock()
						if !stillOpen {
							return
						}
						if wp := win.NativeWindow(); wp != nil {
							C.relay_poll_recharge_uri(wp, C.guint(win.ID()))
						}
					})
				}
			}
		}()

		log.Printf("relay[%s]: opening recharge window", site.ID)
		showHere(win, true)
	})
	return openErr
}

func closeRelayRechargeWindow(siteID string) {
	application.InvokeAsync(func() {
		relayRechargeMu.Lock()
		win := relayRechargeWin
		var stop chan struct{}
		if win != nil && (siteID == "" || relayRechargeSiteID == siteID) {
			relayRechargeWin = nil
			relayRechargeSiteID = ""
			stop = relayRechargeStop
			relayRechargeStop = nil
		} else {
			win = nil
		}
		relayRechargeMu.Unlock()
		if stop != nil {
			close(stop)
		}
		if win != nil {
			relayRechargeSessions.Delete(win.ID())
			win.Close()
		}
	})
}

func clearRelayWebData(w Windows, site RelaySite) {
	u, err := url.Parse(site.BaseURL)
	if err != nil || u.Hostname() == "" {
		return
	}
	hosts := []string{strings.ToLower(u.Hostname())}
	h, _ := w.(*host)
	application.InvokeAsync(func() {
		var p unsafe.Pointer
		if h != nil && h.main != nil {
			p = h.main.NativeWindow()
		}
		for _, dom := range hosts {
			cHost := C.CString(dom)
			C.relay_clear_site_data(p, cHost)
			C.free(unsafe.Pointer(cHost))
		}
		log.Printf("relay[%s]: requested scoped webview data removal for %v", site.ID, hosts)
	})
}
