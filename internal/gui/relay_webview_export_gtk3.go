//go:build linux && cgo && gtk3 && !nogui

package gui

import "C"

// Exports live apart from relay_webview_gtk3.go, whose cgo preamble defines functions.
//
//export magpieRelayDecidePolicy
func magpieRelayDecidePolicy(id C.uint, uri *C.char) C.int {
	if uri == nil {
		return 0
	}
	if handleRelayDecidePolicy(uint(id), C.GoString(uri)) {
		return 1
	}
	return 0
}

//export magpieRelayWebViewGone
func magpieRelayWebViewGone(id C.uint) {
	relayLoginSessions.Delete(uint(id))
}

//export magpieRelayCookiesReady
func magpieRelayCookiesReady(id C.uint, cookies *C.char) {
	if cookies == nil {
		handleRelayCookiesReady(uint(id), "")
		return
	}
	handleRelayCookiesReady(uint(id), C.GoString(cookies))
}

//export magpieRelayRechargeDecide
func magpieRelayRechargeDecide(uri *C.char) C.int {
	if uri == nil {
		return 0
	}
	if isRelayRechargeNavigation(C.GoString(uri)) {
		return 1
	}
	return 0
}

//export magpieRelayRechargeURI
func magpieRelayRechargeURI(id C.uint, uri *C.char) {
	if uri == nil {
		return
	}
	handleRelayRechargeURI(uint(id), C.GoString(uri))
}
