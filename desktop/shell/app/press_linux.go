//go:build linux && dev && gtk3

package app

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>

static WebKitWebView *findWebView(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return WEBKIT_WEB_VIEW(w);
	if (!GTK_IS_CONTAINER(w)) return NULL;
	WebKitWebView *found = NULL;
	GList *kids = gtk_container_get_children(GTK_CONTAINER(w));
	for (GList *l = kids; l != NULL && found == NULL; l = l->next) found = findWebView(GTK_WIDGET(l->data));
	g_list_free(kids);
	return found;
}

typedef struct { GtkWidget *window; gchar *js; } pressJob;

static gboolean pressOnMainThread(gpointer data) {
	pressJob *job = data;
	WebKitWebView *wv = findWebView(job->window);
	if (wv != NULL) webkit_web_view_evaluate_javascript(wv, job->js, -1, NULL, NULL, NULL, NULL, NULL);
	g_object_unref(job->window);
	g_free(job->js);
	g_free(job);
	return G_SOURCE_REMOVE;
}

// Clicks the element with this id in the page of the window's webview, on the main thread (the GTK main loop's
// context).
static void clickElement(void *window, const char *cid) {
	pressJob *job = g_new0(pressJob, 1);
	job->window = g_object_ref(GTK_WIDGET(window));
	job->js = g_strdup_printf("(function(){var e=document.getElementById(\"%s\");if(e){e.click();}})();", cid);
	g_idle_add(pressOnMainThread, job);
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
// and its form submission run, under its own policy): the Linux form of press_darwin.go. It exists in a development
// build only, for the smoke, which drives no keyboard or mouse: it is the one place a script is run in a page, and a
// release build has no such code (press_other.go; desktop/shell/lockdown).
func (sh *shell) press(id string) {
	w := sh.mainWindow()
	if w == nil || !pressable.MatchString(id) {
		note("command refused: press needs an element id")
		return
	}
	native := w.NativeWindow()
	if native == nil {
		note("command refused: press needs an element id")
		return
	}
	note("press: %s", id)
	c := C.CString(id)
	defer C.free(unsafe.Pointer(c))
	C.clickElement(native, c)
}
