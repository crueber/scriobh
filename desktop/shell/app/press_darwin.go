//go:build darwin && dev

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <stdlib.h>

static WKWebView *findWebView(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *sub in [v subviews]) {
		WKWebView *w = findWebView(sub);
		if (w != nil) return w;
	}
	return nil;
}

// Clicks the element with this id in the page of every webview of this process (there is one), on the main thread.
static void clickElement(const char *cid) {
	NSString *idString = [NSString stringWithUTF8String:cid];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSString *js = [NSString stringWithFormat:@"(function(){var e=document.getElementById(\"%@\");if(e){e.click();}})();", idString];
		for (NSWindow *w in [NSApp windows]) {
			WKWebView *wv = findWebView([w contentView]);
			if (wv != nil) [wv evaluateJavaScript:js completionHandler:nil];
		}
	});
}
*/
import "C"

import (
	"regexp"
	"unsafe"
)

// pressable is the shape of an id press clicks: nothing that could be read as script.
var pressable = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}$`)

// press clicks the element of the window's page whose id is given, as a person's click would (the page's own handlers
// and its form submission run, under its own policy). It exists in a development build on macOS only, for the smoke,
// which drives no keyboard or mouse: it is the one place a script is run in a page, and a release build has no such code
// (press_other.go; desktop/shell/lockdown). Wails' own ExecJS waits for its runtime, which the server's pages do not load.
func (sh *shell) press(id string) {
	if sh.mainWindow() == nil || !pressable.MatchString(id) {
		note("command refused: press needs an element id")
		return
	}
	note("press: %s", id)
	c := C.CString(id)
	defer C.free(unsafe.Pointer(c))
	C.clickElement(c)
}
