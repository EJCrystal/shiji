#pragma once
#include <stdlib.h>
void tray_init(const char *icon_path);
void tray_update(int count,int visible);
void tray_close(void);
int desktop_init(const char *icon);
void desktop_run(void);
void desktop_quit(void);
void desktop_error(const char *message);
int desktop_open_url(const char *url);
void desktop_recovered(void);
void window_create(int k,const char *html);
void window_show(int k);
void window_hide(int k);
void window_eval(int k,const char *js);
void window_act(int k,int action,int param);
void widget_config(int collapsed, int pinned, double opacity);
void notify_due(const char *body);
void clear_notice(void);
