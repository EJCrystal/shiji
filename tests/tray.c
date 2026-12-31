/*
 * Run from the source directory on a private desktop:
 * cc -Wall -Wextra tests/tray.c -o tests/tray-test -l:libayatana-appindicator3.so.1 -l:libgtk-3.so.0 -l:libgobject-2.0.so.0 -l:libglib-2.0.so.0
 * GDK_BACKEND=x11 GIO_USE_VFS=local dbus-run-session -- xvfb-run -a tests/tray-test
 */
#include <assert.h>
#include "../internal/desktop/tray.c"

extern void gtk_init(int *, char ***);
extern void *gtk_container_get_children(void *);
extern int gtk_widget_get_sensitive(GtkWidget *);
extern void gtk_menu_item_activate(void *);
extern void *g_list_nth_data(void *, unsigned int);
extern void g_list_free(void *);
extern int app_indicator_get_status(AppIndicator *);
extern const char *app_indicator_get_title(AppIndicator *);
extern const char *app_indicator_get_icon(AppIndicator *);
extern void *app_indicator_get_menu(AppIndicator *);

static unsigned int actions;
void goAction(char *action) {
    const char *expected[] = {"show", "add", "widget", "settings", "quit"};
    assert(actions < sizeof expected / sizeof expected[0]);
    assert(strcmp(action, expected[actions++]) == 0);
}

int main(int argc, char **argv) {
    gtk_init(&argc, &argv);
    const char *icon = argc > 1 ? argv[1] : "alarm-symbolic";
    tray_init(icon);
    tray_init(icon);
    assert(indicator && app_indicator_get_status(indicator) == STATUS_ACTIVE);
    assert(strcmp(app_indicator_get_title(indicator), "时记") == 0);
    assert(strcmp(app_indicator_get_icon(indicator), icon) == 0);
    assert(app_indicator_get_menu(indicator) == menu);
    tray_update(3, 1);
    assert(!gtk_widget_get_sensitive(count_item));
    assert(strcmp(gtk_menu_item_get_label(count_item), "3 项待办") == 0);
    assert(strcmp(gtk_menu_item_get_label(widget_item), "隐藏悬浮窗") == 0);
    void *children = gtk_container_get_children(menu);
    int indices[] = {0, 3, 4, 5, 7};
    for (int i = 0; i < 5; ++i)
        gtk_menu_item_activate(g_list_nth_data(children, indices[i]));
    g_list_free(children);
    assert(actions == 5);
    tray_update(0, 0);
    assert(strcmp(gtk_menu_item_get_label(count_item), "0 项待办") == 0);
    assert(strcmp(gtk_menu_item_get_label(widget_item), "显示悬浮窗") == 0);
    tray_close();
    tray_update(3, 1);
    tray_close();
    puts("tray OK");
    return 0;
}
