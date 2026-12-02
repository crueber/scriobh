//go:build linux && gtk3

package app

/*
#cgo pkg-config: webkit2gtk-4.1
#include <stdlib.h>
#include <webkit2/webkit2.h>

// Sends every connection of the default web context's network session, except to 127.0.0.1, to a SOCKS proxy on a
// loopback port where nothing listens, so the webview can open no connection off this computer, whatever WebKit decides
// to fetch or preconnect: the Linux form of netlock_darwin.go. The setting is made, before any webview exists, on the
// context the window's webview is made in: the one useWebviewData made (webviewdata_linux.go), or WebKitGTK's default
// context when there is none. Returns 0 when the context or its data manager cannot be had.
static int lockWebViewNetworkToLoopback(WebKitWebContext *context, const char *deadPort) {
	if (context == NULL) context = webkit_web_context_get_default();
	if (context == NULL) return 0;
	WebKitWebsiteDataManager *manager = webkit_web_context_get_website_data_manager(context);
	if (manager == NULL) return 0;
	gchar *proxy = g_strdup_printf("socks5://127.0.0.1:%s", deadPort);
	const gchar *const ignore[] = { "127.0.0.1", NULL };
	WebKitNetworkProxySettings *settings = webkit_network_proxy_settings_new(proxy, ignore);
	webkit_website_data_manager_set_network_proxy_settings(manager, WEBKIT_NETWORK_PROXY_MODE_CUSTOM, settings);
	webkit_network_proxy_settings_free(settings);
	g_free(proxy);
	return 1;
}
*/
import "C"

import "unsafe"

// lockWebViewNetwork routes the webview's connections off loopback to a dead port (WebKitGTK's custom proxy, on the
// network process the window's webview uses). After useWebviewData.
func lockWebViewNetwork(deadPort string) bool {
	p := C.CString(deadPort)
	defer C.free(unsafe.Pointer(p))
	return C.lockWebViewNetworkToLoopback((*C.WebKitWebContext)(webContext), p) == 1
}
