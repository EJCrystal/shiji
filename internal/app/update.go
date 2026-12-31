package app

import (
	"shiji/internal/desktop"
	"shiji/internal/update"
	"shiji/ui"
)

func (u *app) showUpdate(result update.Result) {
	u.update = result
	u.send(ui.Main, map[string]any{"update": result})
}

func (u *app) handleUpdate(action string) error {
	if u.update.Busy {
		return nil
	}
	if u.update.Restart {
		if action == "restart" {
			u.restart = true
			desktop.Quit()
		}
		return nil
	}
	switch action {
	case "openRelease":
		if u.update.Tag != "" {
			return desktop.OpenURL("https://github.com/" + update.Repository + "/releases/tag/" + u.update.Tag)
		}
	case "checkUpdate":
		out := make(chan update.Result, 1)
		u.updates = out
		u.showUpdate(update.Result{Busy: true, Message: "正在查询 GitHub…"})
		go func() {
			out <- update.Check(u.version, u.executable)
		}()
	case "installUpdate":
		if !u.update.CanInstall {
			return nil
		}
		release := u.update
		out := make(chan update.Result, 2)
		u.updates = out
		u.installing = true
		u.showUpdate(update.Result{Busy: true, Message: "正在下载并校验 " + release.Tag + "…"})
		go func() {
			out <- release.Install(u.executable, func(message string) {
				out <- update.Result{Busy: true, Message: message}
			})
		}()
	}
	return nil
}
