//go:build !nogui && !(linux && cgo && gtk3)

package gui

import (
	"errors"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func openRelayLoginWindow(w Windows, site RelaySite) error {
	h, ok := w.(*host)
	if !ok || h == nil || h.app == nil {
		return errors.New("桌面窗口不可用，请使用粘贴 Token 登录")
	}
	return h.app.Browser.OpenURL(site.BaseURL + "/login")
}

func confirmRelayLoginWindow(Windows, RelaySite) error {
	return errors.New("当前平台请使用粘贴 Token 登录")
}

func closeRelayLoginWindowOnly(string) {}

func closeRelayLoginWindow(Windows, string) {}

func openRelayRechargeWindow(w Windows, site RelaySite) error {
	h, ok := w.(*host)
	if !ok || h == nil || h.app == nil {
		return errors.New("桌面窗口不可用")
	}
	target := site.RechargeURL
	if target == "" {
		target = defaultRechargeURLFor(site.Kind, site.BaseURL)
	}
	return h.app.Browser.OpenURL(target)
}

func closeRelayRechargeWindow(string) {}

func clearRelayWebData(Windows, RelaySite) {}
