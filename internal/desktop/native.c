// Thin GTK3 / WebKitGTK 4.1 bridge. All calls are serialized on the GTK thread.
// Declare only the public ABI we use so a build also works with runtime packages.
#include "native.h"
#include <stdint.h>
#include <stdio.h>
#include <string.h>
typedef void *Ptr;
typedef void (*Callback)(void);
typedef struct {int x,y,width,height;} Rectangle;
typedef struct {double r,g,b,a;} RGBA;
extern void goAction(char *);
extern void goMessage(int, char *);
extern void goTick(void);
extern void g_set_prgname(const char *), g_set_application_name(const char *);
extern void g_object_unref(Ptr),g_free(Ptr);
extern unsigned long g_signal_connect_data(Ptr,const char *,Callback,Ptr,Ptr,int);
extern unsigned int g_timeout_add(unsigned int,int(*)(Ptr),Ptr);
extern Ptr gdk_display_get_default(void),gdk_display_get_default_seat(Ptr),gdk_seat_get_pointer(Ptr);
extern Ptr gdk_display_get_primary_monitor(Ptr),gdk_display_get_monitor(Ptr,int);
extern void gdk_monitor_get_workarea(Ptr, Rectangle *),gdk_device_get_position(Ptr,Ptr,int *,int *);
extern int gtk_init_check(int *,char ***);
extern void gtk_main(void),gtk_main_quit(void);
extern Ptr gtk_window_new(int),gtk_message_dialog_new(Ptr,int,int,int,const char *,...);
extern int gtk_dialog_run(Ptr);
extern int gtk_show_uri_on_window(Ptr,const char *,unsigned int,Ptr);
extern int gtk_window_set_default_icon_from_file(const char *,Ptr);
extern void gtk_window_set_title(Ptr,const char *),gtk_window_set_decorated(Ptr,int),
    gtk_window_set_default_size(Ptr,int,int),gtk_window_set_position(Ptr,int),
    gtk_window_set_skip_taskbar_hint(Ptr,int),gtk_window_set_keep_above(Ptr,int),
    gtk_window_set_urgency_hint(Ptr,int),gtk_window_move(Ptr,int,int),gtk_window_resize(Ptr,int,int),
    gtk_window_present(Ptr),gtk_window_iconify(Ptr),gtk_window_deiconify(Ptr),
    gtk_window_maximize(Ptr),gtk_window_unmaximize(Ptr),gtk_window_begin_move_drag(Ptr,int,int,int,unsigned int),
    gtk_window_begin_resize_drag(Ptr,int,int,int,int,unsigned int);
extern int gtk_window_is_maximized(Ptr);
extern void gtk_widget_set_size_request(Ptr,int,int),gtk_widget_show_all(Ptr),gtk_widget_hide(Ptr),
    gtk_widget_destroy(Ptr),gtk_widget_set_opacity(Ptr,double),gtk_container_add(Ptr,Ptr);
extern Ptr gtk_widget_get_screen(Ptr),gdk_screen_get_rgba_visual(Ptr);
extern int gdk_screen_is_composited(Ptr);
extern void gtk_widget_set_visual(Ptr,Ptr),gtk_widget_set_app_paintable(Ptr,int);
extern Ptr webkit_user_content_manager_new(void),webkit_web_view_new_with_user_content_manager(Ptr),
    webkit_web_view_get_settings(Ptr),webkit_javascript_result_get_js_value(Ptr);
extern void webkit_web_view_load_html(Ptr,const char *,const char *),
    webkit_settings_set_hardware_acceleration_policy(Ptr,int),
    webkit_settings_set_enable_html5_local_storage(Ptr,int),
    webkit_web_view_set_background_color(Ptr,const RGBA *),
    webkit_web_view_evaluate_javascript(Ptr,const char *,long,const char *,const char *,Ptr,Ptr,Ptr);
extern int webkit_user_content_manager_register_script_message_handler(Ptr,const char *);
extern char *jsc_value_to_string(Ptr);
extern int notify_init(const char *),notify_notification_show(Ptr,Ptr),notify_notification_close(Ptr,Ptr);
extern Ptr notify_notification_new(const char *,const char *,const char *);
extern void notify_notification_set_hint(Ptr,const char*,Ptr),notify_notification_set_timeout(Ptr,int);
extern Ptr g_variant_new_boolean(int);
extern char *g_markup_escape_text(const char*,long);
#define CONNECT(w,s,f,d) g_signal_connect_data(w,s,(Callback)f,(Ptr)(intptr_t)(d),NULL,0)
static Ptr wins[3],views[3],notification;
static int notify_ok;
static char *iconfile;
static int tick(Ptr ignored){ (void)ignored; goTick(); return 1; }
static int on_close(Ptr w,Ptr event,Ptr data){
    (void)w;(void)event;
    goMessage((int)(intptr_t)data,"{\"action\":\"close\"}");
    return 1;
}
static int context(Ptr view,Ptr menu,Ptr event,Ptr hit,Ptr data){
    (void)view;(void)menu;(void)event;(void)hit;(void)data;
    return 1;
}
static void on_script(Ptr manager,Ptr value,Ptr data){
    (void)manager;
    char *msg=jsc_value_to_string(webkit_javascript_result_get_js_value(value));
    if (msg) {goMessage((int)(intptr_t)data,msg);g_free(msg);}
}
static void on_crash(Ptr view,int reason,Ptr data){
    (void)view;(void)data;
    fprintf(stderr,"WebKit rendering process stopped (reason %d)\n",reason);
    goMessage((int)(intptr_t)data,"{\"action\":\"reload\"}");
}
static Rectangle workarea(void) {
    Ptr display=gdk_display_get_default();
    Ptr screen=gdk_display_get_primary_monitor(display);
    if (!screen) screen=gdk_display_get_monitor(display,0);
    Rectangle r={0,0,1366,768};
    if(screen) gdk_monitor_get_workarea(screen,&r);
    return r;
}
int desktop_init(const char *icon){
    g_set_prgname("shiji"); g_set_application_name("时记");
    if(!gtk_init_check(NULL,NULL)) return 0;
    iconfile=strdup(icon);
    gtk_window_set_default_icon_from_file(icon,NULL);
    notify_ok=notify_init("时记");
    return 1;
}
void desktop_error(const char *message){
    Ptr dialog=gtk_message_dialog_new(NULL,0,3,2,"%s",message);
    gtk_dialog_run(dialog); gtk_widget_destroy(dialog);
}
static void close_warning(Ptr dialog, int response, Ptr data){
    (void)response; (void)data;
    gtk_widget_destroy(dialog);
}
// A successful recovery must never delay timers or second-launch requests.
void desktop_recovered(void){
    Ptr dialog=gtk_message_dialog_new(NULL,0,1,2,"%s",
        "主数据文件不可用，已从上一次备份恢复。请检查最近的更改。");
    gtk_window_set_title(dialog,"时记 · 数据恢复");
    CONNECT(dialog,"response",close_warning,0);
    gtk_widget_show_all(dialog);
}
void desktop_run(void){
    g_timeout_add(250,tick,NULL);
    gtk_main();
    tray_close();
    clear_notice();
    for(int i=0;i<3;i++) if(wins[i]) gtk_widget_destroy(wins[i]);
    free(iconfile);
}
void desktop_quit(void){gtk_main_quit();}
int desktop_open_url(const char *url){
    return gtk_show_uri_on_window(wins[0],url,0,NULL);
}
void window_create(int k,const char *html){
    if(wins[k]) {webkit_web_view_load_html(views[k],html,NULL);return;}
    Ptr w=wins[k]=gtk_window_new(0);
    const char *titles[]={"时记","时记 · 悬浮清单","时记 · 到时提醒"};
    gtk_window_set_title(w,titles[k]);
    gtk_window_set_decorated(w,0);
    Rectangle r=workarea();
    if(k==0) {
        int width=r.width<1100?r.width-50:1040;
        int height=r.height<790?r.height-54:728;
        gtk_window_set_default_size(w,width,height);
        gtk_widget_set_size_request(w,780,530);
        gtk_window_set_position(w,1);
    } else {
        int width=k==1?344:388,height=k==1?432:268;
        gtk_window_set_skip_taskbar_hint(w,1);
        gtk_window_set_keep_above(w,1);
        gtk_window_set_default_size(w,width,height);
        if(k==1) gtk_window_move(w,r.x+r.width-width-28,r.y+52);
        else gtk_window_move(w,r.x+r.width-width-28,r.y+r.height-height-28);
    }
    Ptr manager=webkit_user_content_manager_new();
    CONNECT(manager,"script-message-received::app",on_script,k);
    webkit_user_content_manager_register_script_message_handler(manager,"app");
    Ptr v=views[k]=webkit_web_view_new_with_user_content_manager(manager);
    g_object_unref(manager);
    Ptr screen=gtk_widget_get_screen(w),visual=gdk_screen_get_rgba_visual(screen);
    if(visual && gdk_screen_is_composited(screen)) {
        gtk_widget_set_visual(w,visual);
        gtk_widget_set_app_paintable(w,1);
        const RGBA clear={0,0,0,0};
        webkit_web_view_set_background_color(v,&clear);
    }
    Ptr settings=webkit_web_view_get_settings(v);
    webkit_settings_set_hardware_acceleration_policy(settings,2);
    webkit_settings_set_enable_html5_local_storage(settings,0);
    CONNECT(w,"delete-event",on_close,k);
    CONNECT(v,"context-menu",context,k);
    CONNECT(v,"web-process-terminated",on_crash,k);
    gtk_container_add(w,v);
    webkit_web_view_load_html(v,html,NULL);
}
void window_show(int k){
    if(!wins[k]) return;
    gtk_widget_show_all(wins[k]);
    gtk_window_deiconify(wins[k]);
    if(k==2)gtk_window_set_urgency_hint(wins[k],1);
    gtk_window_present(wins[k]);
}
void window_hide(int k){if(wins[k]) gtk_widget_hide(wins[k]);}
void window_eval(int k,const char *js){
    if(views[k]) webkit_web_view_evaluate_javascript(views[k],js,-1,NULL,NULL,NULL,NULL,NULL);
}
void widget_config(int collapsed,int pinned,double opacity){
    if(!wins[1])return;
    gtk_window_set_keep_above(wins[1],pinned);
    gtk_widget_set_opacity(wins[1],opacity);
    gtk_window_resize(wins[1],344,collapsed?56:432);
}
void window_act(int k,int action,int param){
    Ptr w=wins[k]; if(!w)return;
    if(action==1){gtk_window_iconify(w);return;}
    if(action==2){if(gtk_window_is_maximized(w)) gtk_window_unmaximize(w);else gtk_window_maximize(w);return;}
    Ptr pointer=gdk_seat_get_pointer(gdk_display_get_default_seat(gdk_display_get_default()));
    int x,y;gdk_device_get_position(pointer,NULL,&x,&y);
    if(action==3)gtk_window_begin_move_drag(w,1,x,y,0);
    if(action==4 && param>=0 && param<=7)gtk_window_begin_resize_drag(w,param,1,x,y,0);
}
void clear_notice(void){
    if(!notification)return;
    notify_notification_close(notification,NULL);
    g_object_unref(notification);notification=NULL;
}
void notify_due(const char *body){
    if(!notify_ok) return;
    clear_notice();
    char *text=g_markup_escape_text(body,-1);
    notification=notify_notification_new("时记 · 到时提醒",text,iconfile);
    g_free(text);
    notify_notification_set_hint(notification,"suppress-sound",g_variant_new_boolean(1));
    notify_notification_set_timeout(notification,6500);
    notify_notification_show(notification,NULL);
}
