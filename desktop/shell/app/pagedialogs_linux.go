//go:build linux && dev && gtk3

package app

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

extern void notePageDialog(int kind);

static WebKitWebView *findPageWebView(GtkWidget *w) {
	if (WEBKIT_IS_WEB_VIEW(w)) return WEBKIT_WEB_VIEW(w);
	if (!GTK_IS_CONTAINER(w)) return NULL;
	WebKitWebView *found = NULL;
	GList *kids = gtk_container_get_children(GTK_CONTAINER(w));
	for (GList *l = kids; l != NULL && found == NULL; l = l->next) found = findPageWebView(GTK_WIDGET(l->data));
	g_list_free(kids);
	return found;
}

// The safe answer to each of a page's own dialogs, given at once and shown to nobody: Cancel for a confirm and a prompt,
// "stay on this page" for a leave-page question; an alert has only OK.
static gboolean answerPageDialog(WebKitWebView *wv, WebKitScriptDialog *dialog, gpointer data) {
	WebKitScriptDialogType kind = webkit_script_dialog_get_dialog_type(dialog);
	switch (kind) {
	case WEBKIT_SCRIPT_DIALOG_CONFIRM:
	case WEBKIT_SCRIPT_DIALOG_BEFORE_UNLOAD_CONFIRM:
		webkit_script_dialog_confirm_set_confirmed(dialog, FALSE);
		break;
	case WEBKIT_SCRIPT_DIALOG_PROMPT:
		webkit_script_dialog_prompt_set_text(dialog, NULL);
		break;
	default:
		break;
	}
	notePageDialog((int)kind);
	return TRUE;
}

static gboolean connectOnMainThread(gpointer window) {
	WebKitWebView *wv = findPageWebView(GTK_WIDGET(window));
	if (wv != NULL && g_object_get_data(G_OBJECT(wv), "scriobh-dev-page-dialogs") == NULL) {
		g_object_set_data(G_OBJECT(wv), "scriobh-dev-page-dialogs", GINT_TO_POINTER(1));
		g_signal_connect(wv, "script-dialog", G_CALLBACK(answerPageDialog), NULL);
		// A camera and a microphone that are not there, so that getUserMedia reaches the window's permission
		// handler (which denies it) instead of failing first for want of a device, as it does in a container.
		webkit_settings_set_enable_mock_capture_devices(webkit_web_view_get_settings(wv), TRUE);
	}
	g_object_unref(window);
	return G_SOURCE_REMOVE;
}

static void answerPageDialogsOf(void *window) {
	g_idle_add(connectOnMainThread, g_object_ref(GTK_WIDGET(window)));
}
*/
import "C"

import (
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//export notePageDialog
func notePageDialog(kind C.int) {
	switch kind {
	case C.WEBKIT_SCRIPT_DIALOG_ALERT:
		note("page dialog (not shown, dismissed): alert")
	case C.WEBKIT_SCRIPT_DIALOG_CONFIRM:
		note("page dialog (not shown, answered Cancel, which is the safe answer): confirm")
	case C.WEBKIT_SCRIPT_DIALOG_PROMPT:
		note("page dialog (not shown, answered Cancel, which is the safe answer): prompt")
	case C.WEBKIT_SCRIPT_DIALOG_BEFORE_UNLOAD_CONFIRM:
		note("page dialog (not shown, answered Stay, which is the safe answer): leave this page")
	default:
		note("page dialog (not shown, dismissed): kind %d", int(kind))
	}
}

// answerPageDialogs gives a page's own dialogs (window.alert, confirm, prompt and the leave-page question) their safe
// answer without showing them, in a development build run with --auto-dialogs (the smoke). WebKitGTK shows these
// itself, inside the webview, and the page's script waits for the answer, so a smoke with nobody at the keyboard would
// stop at the first one (on macOS the webview has no such panel and answers false at once). A release build, and a
// development build without --auto-dialogs, shows them to the person. For the smoke it also gives the webview WebKit's
// mock camera and microphone, so that a page's getUserMedia is refused by the window's permission handler and not by
// the lack of a device.
func (sh *shell) answerPageDialogs(w *application.WebviewWindow) {
	if sh.opts.AutoDialogs == "" {
		return
	}
	go func() {
		for range 200 {
			if native := w.NativeWindow(); native != nil {
				C.answerPageDialogsOf(native)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		note("page dialogs: the window never had a native handle")
	}()
}
