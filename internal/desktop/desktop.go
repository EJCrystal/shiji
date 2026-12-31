// Package desktop owns Shiji's GTK, WebKit, tray and notification bridge.
// The caller must lock the main goroutine to its OS thread before Init and
// perform all window operations there, including those made from callbacks.
package desktop

/*
#cgo linux LDFLAGS: -l:libgtk-3.so.0 -l:libgdk-3.so.0 -l:libgobject-2.0.so.0 -l:libglib-2.0.so.0 -l:libwebkit2gtk-4.1.so.0 -l:libjavascriptcoregtk-4.1.so.0 -l:libayatana-appindicator3.so.1 -l:libnotify.so.4
#include "native.h"
*/
import "C"

import (
	"errors"
	"os"
	"unsafe"
)

// Handler receives tray actions, timer ticks and WebKit messages on the GTK thread.
type Handler interface {
	Action(string)
	Tick()
	Message(window int, data string)
}

// GTK runs one event loop per process. C callbacks address its single handler.
var events Handler

//export goAction
func goAction(action *C.char) { events.Action(C.GoString(action)) }

//export goTick
func goTick() { events.Tick() }

//export goMessage
func goMessage(window C.int, data *C.char) {
	events.Message(int(window), C.GoString(data))
}

func withCString(s string, fn func(*C.char)) {
	p := C.CString(s)
	defer C.free(unsafe.Pointer(p))
	fn(p)
}

func bit(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

func Init(icon string, handler Handler) error {
	if os.Getenv("DISPLAY") != "" && os.Getenv("GDK_BACKEND") == "" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	var ok C.int
	withCString(icon, func(p *C.char) { ok = C.desktop_init(p) })
	if ok == 0 {
		return errors.New("无法连接图形桌面，请在桌面会话中启动时记")
	}
	events = handler
	return nil
}

func Run()       { C.desktop_run() }
func Quit()      { C.desktop_quit() }
func Recovered() { C.desktop_recovered() }

func Error(message string) {
	withCString(message, func(p *C.char) { C.desktop_error(p) })
}

func OpenURL(url string) error {
	var ok C.int
	withCString(url, func(p *C.char) { ok = C.desktop_open_url(p) })
	if ok == 0 {
		return errors.New("无法打开下载页，请检查默认浏览器设置")
	}
	return nil
}

func InitTray(icon string) {
	withCString(icon, func(p *C.char) { C.tray_init(p) })
}

func UpdateTray(count int, widget bool) {
	C.tray_update(C.int(count), bit(widget))
}

func Create(window int, html string) {
	withCString(html, func(p *C.char) { C.window_create(C.int(window), p) })
}

func Show(window int) { C.window_show(C.int(window)) }
func Hide(window int) { C.window_hide(C.int(window)) }

func Eval(window int, js string) {
	withCString(js, func(p *C.char) { C.window_eval(C.int(window), p) })
}

func WindowAction(window, action, value int) {
	C.window_act(C.int(window), C.int(action), C.int(value))
}

func ConfigureWidget(collapsed, pinned bool, opacity float64) {
	C.widget_config(bit(collapsed), bit(pinned), C.double(opacity))
}

func NotifyDue(body string) {
	withCString(body, func(p *C.char) { C.notify_due(p) })
}

func ClearNotice() { C.clear_notice() }
