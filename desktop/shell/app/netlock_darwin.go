package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework WebKit -framework Network -framework Foundation
#import <WebKit/WebKit.h>
#import <Network/Network.h>
#include <stdlib.h>

// Sends every connection of the default website data store, except to 127.0.0.1, to a SOCKS proxy on a loopback port
// where nothing listens, so the webview can open no connection off this computer, whatever WebKit decides to fetch or
// preconnect. macOS 14 and later; returns 0 where it cannot, -1 off the main thread.
//
// WebKit opens a connection to a link's host when the link is clicked, while the navigation policy is still being
// asked, so a refused link still reaches its site (seen in the spike every time without this). The proxy is what keeps
// that connection on this computer.
static int lockWebViewNetworkToLoopback(const char *deadPort) {
	if (![NSThread isMainThread]) return -1;
	if (@available(macOS 14.0, *)) {
		nw_endpoint_t dead = nw_endpoint_create_host("127.0.0.1", deadPort);
		nw_proxy_config_t proxy = nw_proxy_config_create_socksv5(dead);
		nw_proxy_config_add_excluded_domain(proxy, "127.0.0.1");
		[WKWebsiteDataStore defaultDataStore].proxyConfigurations = @[ proxy ];
		return 1;
	}
	return 0;
}
*/
import "C"

import "unsafe"

// lockWebViewNetwork routes the webview's connections off loopback to a dead port. False before macOS 14, where the
// shell runs without it.
func lockWebViewNetwork(deadPort string) bool {
	p := C.CString(deadPort)
	defer C.free(unsafe.Pointer(p))
	return C.lockWebViewNetworkToLoopback(p) == 1
}
