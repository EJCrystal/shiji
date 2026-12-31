package app

import (
	"path/filepath"
	"testing"
	"time"

	"shiji/internal/todo"
	"shiji/ui"
)

// Mark windows as created to test the handlers without a display server.
func headlessApp(t *testing.T) (*app, string, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	path := filepath.Join(dir, "tasks.json")
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	db, err := todo.OpenWithClock(path, clock)
	if err != nil {
		t.Fatal(err)
	}
	return &app{db: db, now: clock, mute: true, made: [ui.WindowCount]bool{true, true, true}}, path, &now
}

func saveTask(t *testing.T, s *todo.Store, input todo.Task) todo.Task {
	t.Helper()
	task, err := s.Save(input)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func atMillis(v int64) *int64 { return &v }

func TestWidgetLaunchAndToggle(t *testing.T) {
	u, path, _ := headlessApp(t)
	u.launch("widget")
	u.launch("widget")
	db, err := todo.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if !u.widget || db.Settings()["widget"] != true {
		t.Fatal("a second --widget launch hid the floating list")
	}
	u.Action("widget")
	if u.widget || u.db.Settings()["widget"] != false {
		t.Fatal("tray action should still toggle the floating list")
	}
	if err := u.handle(ui.Main, message{Action: "prefs", Patch: map[string]any{"widget": true}}); err != nil || !u.widget {
		t.Fatal("widget preference did not take effect", err)
	}
	if err := u.handle(ui.Widget, message{Action: "close"}); err != nil || u.widget {
		t.Fatal("could not close the floating list", err)
	}
}

func TestReminderClockChanges(t *testing.T) {
	u, _, now := headlessApp(t)
	first := saveTask(t, u.db, todo.Task{Title: "会议", Due: atMillis(now.UnixMilli())})
	second := saveTask(t, u.db, todo.Task{Title: "取件", Due: atMillis(now.Add(time.Minute).UnixMilli())})
	u.broadcast()
	if u.alarmsChanged(now.UnixMilli()) || u.nextDue != *second.Due {
		t.Fatal("did not schedule the next reminder")
	}
	*now = now.Add(time.Hour)
	if !u.alarmsChanged(now.UnixMilli()) {
		t.Fatal("missed a deadline after suspend")
	}
	u.broadcast()
	if len(u.due) != 2 || u.nextDue != 0 {
		t.Fatal("did not collect both reminders")
	}
	*now = now.Add(-time.Hour)
	if !u.alarmsChanged(now.UnixMilli()) {
		t.Fatal("did not notice the clock moved back")
	}
	u.broadcast()
	if len(u.due) != 1 || u.due[0].ID != first.ID || u.nextDue != *second.Due ||
		!u.alarmsChanged(*second.Due) || u.alarmsChanged(*second.Due-1) {
		t.Fatal("incorrect alarm boundary after clock adjustment")
	}
}

func TestReminderStaleActions(t *testing.T) {
	u, _, clock := headlessApp(t)
	now := clock.UnixMilli()
	first := saveTask(t, u.db, todo.Task{Title: "散步", Due: &now})
	second := saveTask(t, u.db, todo.Task{Title: "喝水", Due: &now})
	third := saveTask(t, u.db, todo.Task{Title: "取件", Due: &now})
	u.broadcast()
	for _, m := range []message{
		{Action: "close", ID: third.ID},
		{Action: "toggle", ID: first.ID},
		{Action: "snooze", ID: second.ID, Value: 5},
	} {
		for range 2 {
			if err := u.handle(ui.Reminder, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := u.handle(ui.Reminder, message{Action: "dismiss", ID: second.ID}); err != nil {
		t.Fatal(err)
	}
	tasks := u.db.Tasks()
	if len(u.due) != 0 || tasks[2].Completed == nil || tasks[1].Dismissed ||
		u.nextDue != now+300000 || !tasks[0].Dismissed {
		t.Fatal("a stale action undid completion, dismissed a snooze or changed the wrong task", tasks)
	}
}
