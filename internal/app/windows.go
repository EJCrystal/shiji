package app

import (
	"encoding/json"
	"log"

	"shiji/internal/desktop"
	"shiji/internal/xdg"
	"shiji/ui"
)

func (u *app) create(k int) {
	if u.made[k] {
		return
	}
	u.made[k] = true
	desktop.Create(k, ui.HTML(k))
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
	desktop.Eval(k, "window.receive("+string(b)+")")
}

func (u *app) showMain(action string) {
	u.create(ui.Main)
	desktop.Show(ui.Main)
	if action != "" {
		if u.ready[ui.Main] {
			u.send(ui.Main, map[string]any{"open": action})
		} else {
			u.nextAction = action
		}
	}
}

func (u *app) configureWidget(s map[string]any) {
	wasVisible := u.widget
	u.widget = s["widget"] == true
	if !u.widget {
		desktop.Hide(ui.Widget)
		return
	}
	u.create(ui.Widget)
	opacity, ok := s["opacity"].(float64)
	if !ok {
		opacity = 100
	}
	desktop.ConfigureWidget(s["collapsed"] == true, s["pinned"] != false, max(40, min(100, opacity))/100)
	if !wasVisible {
		desktop.Show(ui.Widget)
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

func (u *app) broadcast() {
	tasks, s := u.db.Tasks(), u.db.Settings()
	s["autostart"] = xdg.AutostartEnabled()
	s["widget"] = u.widget
	u.refreshDue(u.now().UnixMilli(), tasks, s)
	count := 0
	for _, t := range tasks {
		if t.Completed == nil {
			count++
		}
	}
	desktop.UpdateTray(count, u.widget)
	state := map[string]any{"tasks": tasks, "settings": s}
	u.send(ui.Main, state)
	u.send(ui.Widget, state)
	u.send(ui.Reminder, map[string]any{"tasks": u.due, "settings": s})
}

func (u *app) notice(k int, text string) {
	if !u.ready[k] {
		desktop.Error(text)
		return
	}
	u.send(k, map[string]string{"notice": text})
}

func (u *app) Action(which string) {
	switch which {
	case "show":
		u.showMain("")
	case "settings", "add":
		u.showMain(which)
	case "widget":
		if err := u.toggleWidget(); err != nil {
			u.notice(ui.Main, err.Error())
		}
	case "quit":
		if u.installing {
			u.showMain("settings")
			u.notice(ui.Main, "正在更新，请稍后再退出")
			return
		}
		desktop.Quit()
	}
}

// The tray's widget action toggles visibility, but launching with --widget
// always brings the floating list to the front, including on a second launch.
func (u *app) launch(which string) {
	if which == "widget" && u.widget {
		desktop.Show(ui.Widget)
		return
	}
	u.Action(which)
}
