//go:build nogui

package gui

import "errors"

func openRelayLoginWindow(Windows, RelaySite) error {
	return errors.New("当前无图形桌面环境，请使用粘贴 Token 登录")
}

func confirmRelayLoginWindow(Windows, RelaySite) error {
	return errors.New("当前无图形桌面环境，请使用粘贴 Token 登录")
}

func closeRelayLoginWindowOnly(string) {}

func closeRelayLoginWindow(Windows, string) {}

func openRelayRechargeWindow(Windows, RelaySite) error {
	return errors.New("当前无图形桌面环境，请在浏览器中打开充值页面")
}

func closeRelayRechargeWindow(string) {}

func clearRelayWebData(Windows, RelaySite) {}
