package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework WebKit -framework Network -framework Foundation
#import <WebKit/WebKit.h>
#import <Network/Network.h>
#include <stdlib.h>

// Sends every connection of the default website data store to a SOCKS proxy on a loopback port. With exclude set,
// 127.0.0.1 is excluded (the port build's lock); without it nothing is, so the webview can open no connection that
// does not go to that one port. macOS 14 and later; 0 where it cannot, -1 off the main thread.
static int lockWebView(const char *port, int exclude) {
	if (![NSThread isMainThread]) return -1;
	if (@available(macOS 14.0, *)) {
		nw_endpoint_t dead = nw_endpoint_create_host("127.0.0.1", port);
		nw_proxy_config_t proxy = nw_proxy_config_create_socksv5(dead);
		if (exclude) nw_proxy_config_add_excluded_domain(proxy, "127.0.0.1");
		[WKWebsiteDataStore defaultDataStore].proxyConfigurations = @[ proxy ];
		return 1;
	}
	return 0;
}
*/
import "C"

import "unsafe"

func lockWebViewNetwork(port string, exclude bool) bool {
	p := C.CString(port)
	defer C.free(unsafe.Pointer(p))
	e := C.int(0)
	if exclude {
		e = 1
	}
	return C.lockWebView(p, e) == 1
}
