//go:build linux && dev && gtk3

package app

/*
#cgo pkg-config: gtk+-3.0 gdk-x11-3.0 x11 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <gdk/gdkx.h>
#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <webkit2/webkit2.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

static gboolean holdsWebView(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return TRUE;
	if (!GTK_IS_CONTAINER(w)) return FALSE;
	gboolean found = FALSE;
	GList *kids = gtk_container_get_children(GTK_CONTAINER(w));
	for (GList *l = kids; l != NULL && !found; l = l->next) found = holdsWebView(GTK_WIDGET(l->data));
	g_list_free(kids);
	return found;
}

// Windows GTK knows in this process: all of its toplevels, and those visible. classes gets each one's type name, ":webview"
// when it holds a webview, and "(hidden)" when it is not visible, for the record.
static void gtkWindows(int *all, int *visible, char *classes, int size) {
	*all = 0; *visible = 0;
	GString *names = g_string_new("");
	GList *tops = gtk_window_list_toplevels();
	for (GList *l = tops; l != NULL; l = l->next) {
		GtkWidget *w = GTK_WIDGET(l->data);
		gboolean shown = gtk_widget_get_visible(w);
		(*all)++;
		if (shown) (*visible)++;
		if (names->len > 0) g_string_append_c(names, ',');
		g_string_append_printf(names, "%s%s%s", G_OBJECT_TYPE_NAME(w), holdsWebView(w) ? ":webview" : "", shown ? "" : "(hidden)");
	}
	g_list_free(tops);
	snprintf(classes, size, "%s", names->str);
	g_string_free(names, TRUE);
}

// Windows the X server shows for this process: top-level windows (children of the root) that are mapped and viewable
// and whose _NET_WM_PID is this process, whoever made them. -1 when the display is not X11 (a Wayland session).
static int serverWindows(void) {
	GdkDisplay *gd = gdk_display_get_default();
	if (gd == NULL || !GDK_IS_X11_DISPLAY(gd)) return -1;
	Display *d = GDK_DISPLAY_XDISPLAY(gd);
	Atom pidAtom = XInternAtom(d, "_NET_WM_PID", True);
	if (pidAtom == None) return 0;
	// A window can go between the list and the question about it (WebKit's and GTK's own come and go): the X error
	// that answers is caught here, or GDK would end the program.
	gdk_x11_display_error_trap_push(gd);
	Window root = DefaultRootWindow(d), parent, *kids = NULL;
	unsigned int n = 0;
	if (!XQueryTree(d, root, &root, &parent, &kids, &n)) { gdk_x11_display_error_trap_pop_ignored(gd); return -1; }
	int count = 0;
	pid_t me = getpid();
	for (unsigned int i = 0; i < n; i++) {
		XWindowAttributes a;
		if (!XGetWindowAttributes(d, kids[i], &a) || a.map_state != IsViewable || a.override_redirect) continue;
		Atom type; int format; unsigned long items, after; unsigned char *prop = NULL;
		if (XGetWindowProperty(d, kids[i], pidAtom, 0, 1, False, XA_CARDINAL, &type, &format, &items, &after, &prop) == Success && prop != NULL) {
			if (items == 1 && format == 32 && (pid_t)(*(unsigned long *)prop) == me) count++;
			XFree(prop);
		}
	}
	if (kids != NULL) XFree(kids);
	gdk_x11_display_error_trap_pop_ignored(gd);
	return count;
}
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// nativeWindows describes the windows of this process as GTK and the X server see them, independent of what Wails
// knows about: the Linux form of windows_darwin.go (GTK's toplevels for AppKit's windows, the X server's mapped windows
// of this process for the window server's list). Override-redirect windows (menus, tooltips) are not a page and are not
// counted by the server.
func nativeWindows() string {
	return application.InvokeSyncWithResult(func() string {
		var all, visible C.int
		classes := make([]byte, 512)
		C.gtkWindows(&all, &visible, (*C.char)(unsafe.Pointer(&classes[0])), C.int(len(classes)))
		return fmt.Sprintf("gtk-visible=%d server-on-screen=%d gtk=%d [%s]", int(visible), int(C.serverWindows()), int(all), C.GoString((*C.char)(unsafe.Pointer(&classes[0]))))
	})
}
