package app

import (
	"fmt"

	"shiji/internal/desktop"
	"shiji/internal/todo"
	"shiji/ui"
)

// All mutations and GTK operations run on the same OS thread. Compare against
// wall time on each timer tick so suspend and system clock changes are handled.
func (u *app) alarmsChanged(now int64) bool {
	// Pending is sorted. A backwards clock adjustment can put the last
	// pending alarm back in the future even when nextDue was zero.
	return (u.nextDue > 0 && now >= u.nextDue) ||
		(len(u.due) > 0 && *u.due[len(u.due)-1].Due > now)
}

func (u *app) refreshDue(now int64, tasks []todo.Task, settings map[string]any) {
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
			desktop.Hide(ui.Reminder)
			desktop.ClearNotice()
		}
		return
	}
	for _, t := range list {
		if at, ok := old[t.ID]; ok && at == *t.Due {
			continue
		}
		u.create(ui.Reminder)
		desktop.Show(ui.Reminder)
		if settings["sound"] != false && !u.mute {
			desktop.PlaySound()
		}
		if settings["notify"] != false && !u.mute {
			body := t.Title
			if len(list) > 1 {
				body = fmt.Sprintf("%s（共 %d 项到期）", body, len(list))
			}
			desktop.NotifyDue(body)
		}
		return
	}
	// A handled item must not leave a stale title or count in the desktop
	// notification while the reminder window advances to the next item.
	if len(old) != len(list) || settings["notify"] == false {
		desktop.ClearNotice()
	}
}
