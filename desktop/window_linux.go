package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
#include <string.h>
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

static GtkWidget *sc_win;
static int sc_keep_open;

static int sc_local(const char *uri) {
	return g_str_has_prefix(uri, "http://127.0.0.1:") || g_str_has_prefix(uri, "http://localhost:") ||
		g_str_has_prefix(uri, "http://[::1]:") || g_str_has_prefix(uri, "about:");
}

static void sc_open_external(const char *uri) {
	if (g_str_has_prefix(uri, "https://") || g_str_has_prefix(uri, "http://"))
		g_app_info_launch_default_for_uri(uri, NULL, NULL);
}

// Links that leave the app, like the docs, open in the browser.
static gboolean sc_decide(WebKitWebView *v, WebKitPolicyDecision *d, WebKitPolicyDecisionType t, gpointer data) {
	if (t != WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION && t != WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION)
		return FALSE;
	WebKitNavigationAction *a = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(d));
	const char *uri = webkit_uri_request_get_uri(webkit_navigation_action_get_request(a));
	if (t == WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION || !sc_local(uri)) {
		sc_open_external(uri);
		webkit_policy_decision_ignore(d);
		return TRUE;
	}
	return FALSE;
}

// Closing the window leaves Sidecar in the tray, when there is one.
static gboolean sc_delete(GtkWidget *w, GdkEvent *e, gpointer data) {
	if (sc_keep_open) {
		gtk_widget_hide(w);
		return TRUE;
	}
	return FALSE;
}

static void sc_destroyed(GtkWidget *w, gpointer data) { gtk_main_quit(); }

static gboolean sc_idle_show(gpointer data) {
	if (sc_win) {
		gtk_widget_show(sc_win);
		gtk_window_present(GTK_WINDOW(sc_win));
	}
	return FALSE;
}

static gboolean sc_idle_quit(gpointer data) {
	gtk_main_quit();
	return FALSE;
}

static void sc_show_window(void) { g_idle_add(sc_idle_show, NULL); }
static void sc_quit(void) { g_idle_add(sc_idle_quit, NULL); }

static int sc_run(const char *url, const char *icon, int keep_open) {
	g_set_prgname("sidecar");
	g_set_application_name("Sidecar");
	if (!gtk_init_check(NULL, NULL)) return 1;
	sc_keep_open = keep_open;
	sc_win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(sc_win), "Sidecar");
	gtk_window_set_default_size(GTK_WINDOW(sc_win), 1120, 780);
	gtk_window_set_position(GTK_WINDOW(sc_win), GTK_WIN_POS_CENTER);
	if (icon[0]) gtk_window_set_icon_from_file(GTK_WINDOW(sc_win), icon, NULL);
	else gtk_window_set_icon_name(GTK_WINDOW(sc_win), "sidecar");
	GtkWidget *view = webkit_web_view_new();
	WebKitSettings *s = webkit_web_view_get_settings(WEBKIT_WEB_VIEW(view));
	webkit_settings_set_javascript_can_access_clipboard(s, TRUE);
	gtk_container_add(GTK_CONTAINER(sc_win), view);
	g_signal_connect(view, "decide-policy", G_CALLBACK(sc_decide), NULL);
	g_signal_connect(sc_win, "delete-event", G_CALLBACK(sc_delete), NULL);
	g_signal_connect(sc_win, "destroy", G_CALLBACK(sc_destroyed), NULL);
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
	gtk_widget_show_all(sc_win);
	gtk_main();
	return 0;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
)

func runWindow(addr string) error {
	tray := hasTray()
	if tray {
		start, end := systray.RunWithExternalLoop(nil, nil)
		startTray(func(onReady func()) {
			go func() {
				start()
				onReady()
			}()
		})
		defer end()
	}
	cu, ci := C.CString(addr), C.CString(windowIcon())
	defer C.free(unsafe.Pointer(cu))
	defer C.free(unsafe.Pointer(ci))
	keep := C.int(0)
	if tray {
		keep = 1
	}
	if C.sc_run(cu, ci, keep) != 0 {
		return errors.New("couldn't open a window, as there's no display")
	}
	return nil
}

func showWindow() { C.sc_show_window() }
func quitWindow() { C.sc_quit() }

// hasTray says whether the desktop shows StatusNotifier tray icons. Without
// one, closing the window closes it, and Sidecar keeps running in the
// background as before.
func hasTray() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var owned bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&owned)
	return err == nil && owned
}

func trayIcon() []byte { return icon("tray.png") }

// windowIcon finds the icon installed next to Sidecar; the desktop's own
// "sidecar" icon is used otherwise.
func windowIcon() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	for _, p := range []string{
		filepath.Join(dir, "sidecar.png"),
		filepath.Join(dir, "..", "share", "icons", "hicolor", "256x256", "apps", "sidecar.png"),
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func openURL(u string) { exec.Command("xdg-open", u).Start() }

func hideConsole(*exec.Cmd) {}

func setLoginPath() {}

func fail(err error) { fmt.Fprintln(os.Stderr, "Sidecar:", err) }
