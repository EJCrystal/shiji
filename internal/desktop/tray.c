// GTK 3 + Ayatana AppIndicator ABI. The Ubuntu runtime packages provide
// these symbols even when the optional development headers are absent.
#include <stdio.h>
#include <string.h>

typedef struct _AppIndicator AppIndicator;
typedef struct _GtkWidget GtkWidget;
typedef void (*Callback)(void);

extern GtkWidget *gtk_menu_new(void);
extern GtkWidget *gtk_menu_item_new_with_label(const char *);
extern GtkWidget *gtk_separator_menu_item_new(void);
extern void gtk_menu_shell_append(void *, GtkWidget *);
extern void gtk_widget_set_sensitive(GtkWidget *, int);
extern void gtk_widget_show_all(GtkWidget *);
extern void gtk_widget_destroy(GtkWidget *);
extern void gtk_menu_item_set_label(void *, const char *);
extern const char *gtk_menu_item_get_label(void *);
extern unsigned long g_signal_connect_data(void *, const char *, Callback,
                                         void *, void (*)(void *, void *), int);
extern void *g_object_ref_sink(void *);
extern void g_object_unref(void *);
extern AppIndicator *app_indicator_new(const char *, const char *, int);
extern void app_indicator_set_menu(AppIndicator *, void *);
extern void app_indicator_set_title(AppIndicator *, const char *);
extern void app_indicator_set_status(AppIndicator *, int);
extern void app_indicator_set_secondary_activate_target(AppIndicator *, GtkWidget *);

extern void goAction(char *action);

enum { CATEGORY_APPLICATION_STATUS = 0, STATUS_PASSIVE = 0, STATUS_ACTIVE = 1 };

static AppIndicator *indicator;
static GtkWidget *menu, *count_item, *widget_item;

static void activated(GtkWidget *item, void *action) {
    (void)item;
    goAction(action);
}

static GtkWidget *add_item(const char *label, char *action) {
    GtkWidget *item = gtk_menu_item_new_with_label(label);
    if (action)
        g_signal_connect_data(item, "activate", (Callback)activated, action, NULL, 0);
    else
        gtk_widget_set_sensitive(item, 0);
    gtk_menu_shell_append(menu, item);
    return item;
}

// All tray operations must run on the GTK thread. Ayatana handles the
// StatusNotifierWatcher registration, D-Bus menu and legacy XEmbed fallback.
void tray_init(const char *icon_path) {
    if (indicator) return;
    indicator = app_indicator_new("shiji", icon_path, CATEGORY_APPLICATION_STATUS);
    if (!indicator) return;

    menu = g_object_ref_sink(gtk_menu_new());
    GtkWidget *show_item = add_item("打开时记", "show");
    count_item = add_item("0 项待办", NULL);
    gtk_menu_shell_append(menu, gtk_separator_menu_item_new());
    add_item("新建待办", "add");
    widget_item = add_item("显示悬浮窗", "widget");
    add_item("设置", "settings");
    gtk_menu_shell_append(menu, gtk_separator_menu_item_new());
    add_item("退出时记", "quit");
    gtk_widget_show_all(menu);
    app_indicator_set_title(indicator, "时记");
    app_indicator_set_menu(indicator, menu);
    app_indicator_set_secondary_activate_target(indicator, show_item);
    app_indicator_set_status(indicator, STATUS_ACTIVE);
}

void tray_update(int count, int widget_visible) {
    if (!indicator) return;
    char count_text[48];
    snprintf(count_text, sizeof count_text, "%d 项待办", count);
    const char *widget_text = widget_visible ? "隐藏悬浮窗" : "显示悬浮窗";
    if (strcmp(gtk_menu_item_get_label(count_item), count_text))
        gtk_menu_item_set_label(count_item, count_text);
    if (strcmp(gtk_menu_item_get_label(widget_item), widget_text))
        gtk_menu_item_set_label(widget_item, widget_text);
}

void tray_close(void) {
    if (!indicator) return;
    app_indicator_set_status(indicator, STATUS_PASSIVE);
    g_object_unref(indicator);
    indicator = NULL;
    gtk_widget_destroy(menu);
    g_object_unref(menu);
    menu = count_item = widget_item = NULL;
}
