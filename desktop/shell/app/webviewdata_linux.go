//go:build linux && gtk3

package app

/*
#cgo pkg-config: webkit2gtk-4.1
#include <stdlib.h>
#include <webkit2/webkit2.h>

// Keeps the context's cookies in the file at path, in the text (Netscape cookies.txt) form wry used for the Tauri shell
// (seen in the 2.6.1 AppImage's file), so a sign-in outlives a quit and the Tauri shell's file is read as it is.
// Without this WebKitGTK holds a context's cookies in memory only.
static void keepCookies(WebKitWebContext *context, const char *path) {
	WebKitCookieManager *cookies = webkit_web_context_get_cookie_manager(context);
	webkit_cookie_manager_set_persistent_storage(cookies, path, WEBKIT_COOKIE_PERSISTENT_STORAGE_TEXT);
}
*/
import "C"

import (
	"path/filepath"
	"unsafe"

	"github.com/crueber/scriobh/desktop/shell/datadir"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// webContext is the web context the window's webview is made in once useWebviewData has run (nil before, and when no
// folder can be named): netlock_linux.go locks this context's network.
var webContext unsafe.Pointer

// useWebviewData makes the window's webview keep its website data where the Tauri shell's did,
// ${XDG_DATA_HOME:-~/.local/share}/app.scriobh (datadir.WebviewDir), with its cookies in the file "cookies" there, so the
// pages' storage (local drafts) and the sign-in carry over the switch and outlive a quit. A development build uses a
// folder in the temporary folder. Before any webview exists. Returns the folder, or "" when none could be named (then
// WebKitGTK's default context is used, with its storage named after the program and its cookies in memory).
func useWebviewData() string {
	dir := datadir.DevWebviewDir()
	if !devBuild {
		d, ok := datadir.WebviewDir(datadir.System())
		if !ok {
			return ""
		}
		dir = d
	}
	webContext = application.UseWebsiteDataDirectory(dir)
	p := C.CString(filepath.Join(dir, "cookies"))
	defer C.free(unsafe.Pointer(p))
	C.keepCookies((*C.WebKitWebContext)(webContext), p)
	return dir
}
