package app

import (
	"encoding/json"
	"errors"
	"log"
	"slices"
	"time"

	"shiji/internal/desktop"
	"shiji/internal/todo"
	"shiji/internal/xdg"
	"shiji/ui"
)

type message struct {
	Config struct {
		aiSettings
		ClearKey bool
	}
	Action   string
	ID       string
	Task     todo.Task
	Original *todo.Task
	Value    int
	Patch    map[string]any
	Text     string
}

func (u *app) Message(k int, data string) {
	if k < 0 || k >= ui.WindowCount {
		return
	}
	var m message
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		u.notice(k, "请检查输入的内容")
		return
	}
	if err := u.handle(k, m); err != nil {
		u.send(k, map[string]any{"error": err.Error()})
	}
}

func (u *app) handle(k int, m message) error {
	var err error
	var result todo.Task
	if k == ui.Reminder {
		// The window manager's close signal has no ID. WebKit buttons send
		// their own ID, which may already have been handled in another view.
		if m.Action == "close" && m.ID == "" && len(u.due) > 0 {
			m.ID = u.due[0].ID
		}
		switch m.Action {
		case "close", "toggle", "dismiss", "snooze":
			now := u.now().UnixMilli()
			if !slices.ContainsFunc(u.due, func(t todo.Task) bool { return t.ID == m.ID && *t.Due <= now }) {
				return nil
			}
		}
	}
	switch m.Action {
	case "ready":
		u.ready[k] = true
		if k == ui.Main {
			u.ai.cancel()
			u.send(k, map[string]any{
				"aiConfig": u.ai.public(), "notice": u.ai.loadWarning,
				"version": u.version, "update": u.update,
			})
		}
		u.broadcast()
		if k == ui.Main && u.nextAction != "" {
			u.send(ui.Main, map[string]string{"open": u.nextAction})
			u.nextAction = ""
		}
		return nil
	case "checkUpdate", "installUpdate", "openRelease", "restart":
		if k == ui.Main {
			return u.handleUpdate(m.Action)
		}
		return nil
	case "saveAI", "parseAI", "cancelAI":
		if k == ui.Main {
			u.handleAI(m)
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
		desktop.WindowAction(k, 1, 0)
		return nil
	case "max":
		if k == ui.Main {
			desktop.WindowAction(ui.Main, 2, 0)
		}
		return nil
	case "drag":
		desktop.WindowAction(k, 3, 0)
		return nil
	case "size":
		if k == ui.Main {
			desktop.WindowAction(ui.Main, 4, m.Value)
		}
		return nil
	case "show", "add", "settings", "quit", "widget":
		u.Action(m.Action)
		return nil
	case "edit":
		u.showMain("edit:" + m.ID)
		return nil
	case "close":
		switch k {
		case ui.Main:
			desktop.Hide(ui.Main)
			return nil
		case ui.Widget:
			if u.widget {
				return u.toggleWidget()
			}
			return nil
		case ui.Reminder:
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
			if err = xdg.SetAutostart(enabled); err != nil {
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
		if err = xdg.InstallLauncher(u.icon); err == nil {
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
