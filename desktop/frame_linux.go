//go:build linux && cgo && gtk3

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>

static gboolean announce_own_frame(GSignalInvocationHint *hint, guint n, const GValue *args, gpointer data) {
	gpointer widget = g_value_get_object(&args[0]);
	if (GTK_IS_WINDOW(widget) && !gtk_window_get_decorated(GTK_WINDOW(widget))) {
		GdkWindow *window = gtk_widget_get_window(GTK_WIDGET(widget));
		if (GDK_IS_WAYLAND_WINDOW(window)) {
			gdk_wayland_window_announce_csd(window);
		}
	}
	return TRUE;
}
#endif

static void keep_own_frame(void) {
#ifdef GDK_WINDOWING_WAYLAND
	if (!gtk_init_check(NULL, NULL)) {
		return;
	}
	g_type_class_ref(GTK_TYPE_WINDOW);
	g_signal_add_emission_hook(g_signal_lookup("map", GTK_TYPE_WIDGET), 0, announce_own_frame, NULL, NULL);
#endif
}
*/
import "C"

// keepOwnFrame stops KWin from putting its title bar over a frameless window.
// On Wayland, GTK 3 asks the compositor to decorate every window without a
// title bar widget, even one that asked for no decoration. It runs before
// wails.Run, so every window has said so by the time it shows.
func keepOwnFrame() { C.keep_own_frame() }
