package main

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include <stdlib.h>
#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

static void sc_quit(GtkWidget *w, gpointer d) { gtk_main_quit(); }

static int sc_show(const char *url, const char *icon) {
	g_set_prgname("sidecar");
	if (!gtk_init_check(NULL, NULL)) return 1;
	GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
	gtk_window_set_title(GTK_WINDOW(win), "Sidecar");
	gtk_window_set_default_size(GTK_WINDOW(win), 1120, 780);
	gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_CENTER);
	if (icon[0]) gtk_window_set_icon_from_file(GTK_WINDOW(win), icon, NULL);
	GtkWidget *view = webkit_web_view_new();
	gtk_container_add(GTK_CONTAINER(win), view);
	g_signal_connect(win, "destroy", G_CALLBACK(sc_quit), NULL);
	webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
	gtk_widget_show_all(win);
	gtk_main();
	return 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"unsafe"
)

func show(url string) error {
	icon := ""
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, p := range []string{
			filepath.Join(dir, "sidecar.png"),
			filepath.Join(dir, "..", "share", "icons", "hicolor", "512x512", "apps", "sidecar.png"),
		} {
			if _, err := os.Stat(p); err == nil {
				icon = p
				break
			}
		}
	}
	cu, ci := C.CString(url), C.CString(icon)
	defer C.free(unsafe.Pointer(cu))
	defer C.free(unsafe.Pointer(ci))
	if C.sc_show(cu, ci) != 0 {
		return fmt.Errorf("couldn't open a window: no display")
	}
	return nil
}

func hide(*exec.Cmd) {}

func fail(err error) { fmt.Fprintln(os.Stderr, "Sidecar:", err) }
