package main

/*
#cgo linux LDFLAGS: -l:libgtk-3.so.0 -l:libgdk-3.so.0 -l:libgobject-2.0.so.0 -l:libglib-2.0.so.0 -l:libwebkit2gtk-4.1.so.0 -l:libjavascriptcoregtk-4.1.so.0 -l:libayatana-appindicator3.so.1 -l:libnotify.so.4
#include "native.h"
*/
import "C"

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed ui/*
var assets embed.FS

func asset(name string) []byte {
	b, e := assets.ReadFile("ui/" + name)
	if e != nil {
		panic(e)
	}
	return b
}
func html(k int) string {
	css := strings.ReplaceAll(string(asset("style.css")), "LANDSCAPE", "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(asset("land.svg")))
	css = strings.ReplaceAll(css, "APPICON", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(asset("icon.png")))
	js := []string{"quick.js", "icons.js", "tasks.js"}
	if k == 0 {
		css += "\n" + string(asset("editor.css"))
		js = append(js, "editor.js")
	}
	var scripts strings.Builder
	for _, name := range append(js, "app.js") {
		scripts.Write(asset(name))
		scripts.WriteByte('\n')
	}
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
    <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; form-action 'none'; base-uri 'none'">
    <meta name="viewport" content="width=device-width, initial-scale=1"><title>时记</title><style>%s</style></head>
    <body class="w%d"><div id="root"></div><div id="popup"></div><div id="layer"></div><div id="toast" role="status"></div>
    <script>const kind=%d;
%s
</script></body></html>`, css, k, k, scripts.String())
}

type message struct {
	Action   string
	ID       string
	Task     Task
	Original *Task
	Value    int
	Patch    map[string]any
	Text     string
}
type app struct {
	db          *Store
	icon        string
	made, ready [3]bool
	lastCrash   [3]time.Time
	nextAction  string
	due         []Task
	widget      bool
	mute        bool
	nextDue     int64
}

var a app
var requests = make(chan string, 16)

func cstr(s string, fn func(*C.char)) {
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
func (u *app) create(k int) {
	if u.made[k] {
		return
	}
	u.made[k] = true
	cstr(html(k), func(h *C.char) { C.window_create(C.int(k), h) })
}
func (u *app) send(k int, data any) {
	if !u.ready[k] {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		log.Print(err)
		return
	}
	cstr("window.receive("+string(b)+")", func(v *C.char) { C.window_eval(C.int(k), v) })
}
func (u *app) showMain(action string) {
	u.create(0)
	C.window_show(0)
	if action != "" {
		if u.ready[0] {
			u.send(0, map[string]any{"open": action})
		} else {
			u.nextAction = action
		}
	}
}
func (u *app) configureWidget(s map[string]any) {
	wasVisible := u.widget
	u.widget = s["widget"] == true
	if !u.widget {
		C.window_hide(1)
		return
	}
	u.create(1)
	opacity, ok := s["opacity"].(float64)
	if !ok {
		opacity = 100
	}
	C.widget_config(bit(s["collapsed"] == true), bit(s["pinned"] != false), C.double(max(40, min(100, opacity))/100))
	if !wasVisible {
		C.window_show(1)
	}
}
func (u *app) toggleWidget() error {
	if err := u.db.SetSettings(map[string]any{"widget": !u.widget}); err != nil {
		return err
	}
	u.configureWidget(u.db.Settings())
	u.broadcast()
	return nil
}

// All mutations and GTK operations run on the same OS thread. Compare against
// wall time on each timer tick so suspend and system clock changes are handled.
func (u *app) alarmsChanged(now int64) bool {
	// Pending is sorted. A backwards clock adjustment can put the last
	// pending alarm back in the future even when nextDue was zero.
	return (u.nextDue > 0 && now >= u.nextDue) ||
		(len(u.due) > 0 && *u.due[len(u.due)-1].Due > now)
}

func (u *app) refreshDue(now int64, tasks []Task, settings map[string]any) {
	u.nextDue = 0
	for _, t := range tasks {
		if t.Completed == nil && t.Due != nil && !t.Dismissed && *t.Due > now && (u.nextDue == 0 || *t.Due < u.nextDue) {
			u.nextDue = *t.Due
		}
	}
	list := u.db.Pending(now)
	old := make(map[string]int64, len(u.due))
	for _, t := range u.due {
		old[t.ID] = *t.Due
	}
	u.due = list
	if len(list) == 0 {
		if len(old) > 0 {
			C.window_hide(2)
			C.clear_notice()
		}
		return
	}
	for _, t := range list {
		if at, ok := old[t.ID]; ok && at == *t.Due {
			continue
		}
		u.create(2)
		C.window_show(2)
		if settings["sound"] != false && !u.mute {
			go func() {
				if err := exec.Command("canberra-gtk-play", "-i", "message-new-instant", "-d", "时记提醒").Run(); err != nil {
					_ = exec.Command("paplay", "/usr/share/sounds/freedesktop/stereo/message.oga").Run()
				}
			}()
		}
		if settings["notify"] != false && !u.mute {
			body := t.Title
			if len(list) > 1 {
				body = fmt.Sprintf("%s（共 %d 项到期）", body, len(list))
			}
			cstr(body, func(b *C.char) { C.notify_due(b) })
		}
		return
	}
	// A handled item must not leave a stale title or count in the desktop
	// notification while the reminder window advances to the next item.
	if len(old) != len(list) || settings["notify"] == false {
		C.clear_notice()
	}
}
func (u *app) broadcast() {
	tasks, s := u.db.Tasks(), u.db.Settings()
	s["autostart"] = autostartEnabled()
	s["widget"] = u.widget
	u.refreshDue(u.db.now().UnixMilli(), tasks, s)
	count := 0
	for _, t := range tasks {
		if t.Completed == nil {
			count++
		}
	}
	C.tray_update(C.int(count), bit(u.widget))
	state := map[string]any{"tasks": tasks, "settings": s}
	u.send(0, state)
	u.send(1, state)
	u.send(2, map[string]any{"tasks": u.due, "settings": s})
}
func (u *app) notice(k int, text string) {
	if !u.ready[k] {
		cstr(text, func(t *C.char) { C.desktop_error(t) })
		return
	}
	u.send(k, map[string]string{"notice": text})
}
func (u *app) action(which string) {
	switch which {
	case "show":
		u.showMain("")
	case "settings", "add":
		u.showMain(which)
	case "widget":
		if err := u.toggleWidget(); err != nil {
			u.notice(0, err.Error())
		}
	case "quit":
		C.desktop_quit()
	}
}

// The tray's widget action toggles visibility, but launching with --widget
// always brings the floating list to the front, including on a second launch.
func (u *app) launch(which string) {
	if which == "widget" && u.widget {
		C.window_show(1)
		return
	}
	u.action(which)
}

//export goAction
func goAction(action *C.char) { a.action(C.GoString(action)) }

//export goTick
func goTick() {
	select {
	case action := <-requests:
		a.launch(action)
	default:
	}
	if a.alarmsChanged(a.db.now().UnixMilli()) {
		a.broadcast()
	}
}

//export goMessage
func goMessage(window C.int, data *C.char) {
	var m message
	k := int(window)
	if err := json.Unmarshal([]byte(C.GoString(data)), &m); err != nil {
		a.notice(k, "请检查输入的内容")
		return
	}
	if err := a.handle(k, m); err != nil {
		a.send(k, map[string]any{"error": err.Error()})
	}
}
func (u *app) handle(k int, m message) error {
	var err error
	var result Task
	if k == 2 {
		// The window manager's close signal has no ID. WebKit buttons send
		// their own ID, which may already have been handled in another view.
		if m.Action == "close" && m.ID == "" && len(u.due) > 0 {
			m.ID = u.due[0].ID
		}
		switch m.Action {
		case "close", "toggle", "dismiss", "snooze":
			now := u.db.now().UnixMilli()
			if !slices.ContainsFunc(u.due, func(t Task) bool { return t.ID == m.ID && *t.Due <= now }) {
				return nil
			}
		}
	}
	switch m.Action {
	case "ready":
		u.ready[k] = true
		u.broadcast()
		if k == 0 && u.nextAction != "" {
			u.send(0, map[string]string{"open": u.nextAction})
			u.nextAction = ""
		}
		return nil
	case "log":
		log.Printf("UI %d: %s", k, m.Text)
		return nil
	case "reload":
		if time.Since(u.lastCrash[k]) < 5*time.Second {
			u.notice(k, "界面进程意外退出，请重新启动时记")
			return nil
		}
		u.lastCrash[k] = time.Now()
		u.made[k] = false
		u.ready[k] = false
		u.create(k)
		return nil
	case "min":
		C.window_act(C.int(k), 1, 0)
		return nil
	case "max":
		if k == 0 {
			C.window_act(0, 2, 0)
		}
		return nil
	case "drag":
		C.window_act(C.int(k), 3, 0)
		return nil
	case "size":
		if k == 0 {
			C.window_act(0, 4, C.int(m.Value))
		}
		return nil
	case "show", "add", "settings", "quit", "widget":
		u.action(m.Action)
		return nil
	case "edit":
		u.showMain("edit:" + m.ID)
		return nil
	case "close":
		switch k {
		case 0:
			C.window_hide(0)
			return nil
		case 1:
			if u.widget {
				return u.toggleWidget()
			}
			return nil
		case 2:
			result, err = u.db.Dismiss(m.ID)
		}
	case "save":
		result, err = u.db.SaveEdit(m.Task, m.Original)
	case "delete":
		err = u.db.Delete(m.ID)
	case "toggle":
		result, err = u.db.Toggle(m.ID)
	case "snooze":
		result, err = u.db.Snooze(m.ID, m.Value)
	case "dismiss":
		result, err = u.db.Dismiss(m.ID)
	case "prefs":
		if enabled, ok := m.Patch["autostart"].(bool); ok {
			if err = setAutostart(enabled); err != nil {
				return err
			}
			delete(m.Patch, "autostart")
		}
		if len(m.Patch) > 0 {
			err = u.db.SetSettings(m.Patch)
		}
		if err == nil {
			u.configureWidget(u.db.Settings())
		}
	case "install":
		if err = installLauncher(u.icon); err == nil {
			u.notice(k, "已添加到应用菜单，可搜索「时记」启动")
		}
		return err
	default:
		return errors.New("无法识别的操作")
	}
	if err != nil {
		return err
	}
	u.broadcast()
	u.send(k, map[string]any{"ok": m.Action, "result": result})
	return nil
}

// The lock covers the database even across separate graphical sessions.
// A second launch forwards its UI request to the existing desktop process.
func run() error {
	action := "show"
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--background":
			action = "background"
		case "--add":
			action = "add"
		case "--widget":
			action = "widget"
		case "--version":
			fmt.Println("时记 1.0.0")
			return nil
		case "--help":
			fmt.Println("shiji [--add | --widget | --background | --version]")
			return nil
		default:
			return fmt.Errorf("未知参数 %s", os.Args[1])
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "share")
	}
	root := filepath.Join(base, "shiji")
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(root, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	socket := filepath.Join(root, "instance.sock")
	if len(socket) >= 105 {
		info, err := lock.Stat()
		if err != nil {
			return err
		}
		socket = fmt.Sprintf("@shiji-%d-%d", os.Getuid(), info.Sys().(*syscall.Stat_t).Ino)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		if action == "background" {
			return nil
		}
		for i := 0; i < 12; i++ {
			c, e := net.DialTimeout("unix", socket, 300*time.Millisecond)
			if e == nil {
				_, e = io.WriteString(c, action)
				c.Close()
				return e
			}
			time.Sleep(100 * time.Millisecond)
		}
		return errors.New("时记已在运行，请从托盘打开")
	}
	if socket[0] != '@' {
		_ = os.Remove(socket)
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	go func() {
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			_ = c.SetReadDeadline(time.Now().Add(time.Second))
			data, e := io.ReadAll(io.LimitReader(c, 32))
			c.Close()
			if e == nil {
				switch string(data) {
				case "widget", "show", "add":
					requests <- string(data)
				}
			}
		}
	}()
	a.icon = filepath.Join(root, "shiji.png")
	if err = writeSnapshot(a.icon, asset("icon.png")); err != nil {
		return err
	}
	if os.Getenv("DISPLAY") != "" && os.Getenv("GDK_BACKEND") == "" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	a.mute = os.Getenv("SHIJI_SILENT") == "1"
	var desktop C.int
	cstr(a.icon, func(p *C.char) { desktop = C.desktop_init(p) })
	if desktop == 0 {
		return errors.New("无法连接图形桌面，请在桌面会话中启动时记")
	}
	a.db, err = NewStore(filepath.Join(root, "tasks.json"))
	if err != nil {
		a.notice(0, err.Error())
		return err
	}
	if a.db.Recovered {
		C.desktop_recovered()
	}
	cstr(a.icon, func(p *C.char) { C.tray_init(p) })
	a.configureWidget(a.db.Settings())
	a.launch(action)
	a.broadcast()
	C.desktop_run()
	return nil
}
func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
