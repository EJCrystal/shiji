// Package app coordinates the task store, desktop windows and reminders.
// GTK calls all event handlers on the same OS thread.
package app

import (
	"os"
	"path/filepath"
	"time"

	"shiji/internal/atomicfile"
	"shiji/internal/desktop"
	"shiji/internal/instance"
	"shiji/internal/todo"
	"shiji/internal/xdg"
	"shiji/ui"
)

type app struct {
	db          *todo.Store
	now         func() time.Time
	requests    <-chan string
	icon        string
	made, ready [ui.WindowCount]bool
	lastCrash   [ui.WindowCount]time.Time
	nextAction  string
	due         []todo.Task
	widget      bool
	mute        bool
	nextDue     int64
}

// Run handles a launch request on the locked main thread. Only the first
// process opens the database and runs the desktop event loop.
func Run(action string) error {
	base, err := xdg.DataHome()
	if err != nil {
		return err
	}
	root := filepath.Join(base, "shiji")
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	inst, err := instance.Acquire(root, action)
	if err != nil || inst == nil {
		return err
	}
	defer inst.Close()

	u := &app{
		now:      time.Now,
		requests: inst.Requests(),
		icon:     filepath.Join(root, "shiji.png"),
		mute:     os.Getenv("SHIJI_SILENT") == "1",
	}
	if err := atomicfile.Write(u.icon, ui.Icon()); err != nil {
		return err
	}
	if err := desktop.Init(u.icon, u); err != nil {
		return err
	}
	u.db, err = todo.Open(filepath.Join(root, "tasks.json"))
	if err != nil {
		desktop.Error(err.Error())
		return err
	}
	if u.db.Recovered {
		desktop.Recovered()
	}
	desktop.InitTray(u.icon)
	u.configureWidget(u.db.Settings())
	u.launch(action)
	u.broadcast()
	desktop.Run()
	return nil
}

func (u *app) Tick() {
	select {
	case action := <-u.requests:
		u.launch(action)
	default:
	}
	if u.alarmsChanged(u.now().UnixMilli()) {
		u.broadcast()
	}
}
