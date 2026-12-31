package main

import (
	"testing"
	"time"
)

// Skip window creation and sounds. The bridge ignores window operations until
// desktop_init, so the same event handlers can run without a display server.
func headlessApp(t *testing.T) *app {
	t.Helper()
	desktopEnv(t)
	return &app{db: testStore(t), mute: true, made: [3]bool{true, true, true}}
}

func TestWidgetLaunchAndToggle(t *testing.T) {
	u := headlessApp(t)
	u.launch("widget")
	u.launch("widget")
	if !u.widget || reopenTestStore(t, u.db.path).Settings()["widget"] != true {
		t.Fatal("a second --widget launch hid the floating list")
	}
	u.action("widget")
	if u.widget || u.db.Settings()["widget"] != false {
		t.Fatal("tray action should still toggle the floating list")
	}
	if err := u.handle(0, message{Action: "prefs", Patch: map[string]any{"widget": true}}); err != nil || !u.widget {
		t.Fatal("widget preference did not take effect", err)
	}
	if err := u.handle(1, message{Action: "close"}); err != nil || u.widget {
		t.Fatal("could not close the floating list", err)
	}
}

func TestReminderClockChanges(t *testing.T) {
	u := headlessApp(t)
	now := u.db.now()
	u.db.now = func() time.Time { return now }
	first := saveTask(t, u.db, Task{Title: "会议", Due: atMillis(now.UnixMilli())})
	second := saveTask(t, u.db, Task{Title: "取件", Due: atMillis(now.Add(time.Minute).UnixMilli())})
	u.broadcast()
	if u.alarmsChanged(now.UnixMilli()) || u.nextDue != *second.Due {
		t.Fatal("did not schedule the next reminder")
	}
	now = now.Add(time.Hour)
	if !u.alarmsChanged(now.UnixMilli()) {
		t.Fatal("missed a deadline after suspend")
	}
	u.broadcast()
	if len(u.due) != 2 || u.nextDue != 0 {
		t.Fatal("did not collect both reminders")
	}
	now = now.Add(-time.Hour)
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
	u := headlessApp(t)
	now := u.db.now().UnixMilli()
	first := saveTask(t, u.db, Task{Title: "散步", Due: &now})
	second := saveTask(t, u.db, Task{Title: "喝水", Due: &now})
	third := saveTask(t, u.db, Task{Title: "取件", Due: &now})
	u.broadcast()
	for _, m := range []message{
		{Action: "close", ID: third.ID},
		{Action: "toggle", ID: first.ID},
		{Action: "snooze", ID: second.ID, Value: 5},
	} {
		for range 2 {
			if err := u.handle(2, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := u.handle(2, message{Action: "dismiss", ID: second.ID}); err != nil {
		t.Fatal(err)
	}
	tasks := u.db.Tasks()
	if len(u.due) != 0 || tasks[2].Completed == nil || tasks[1].Dismissed ||
		u.nextDue != now+300000 || !tasks[0].Dismissed {
		t.Fatal("a stale action undid completion, dismissed a snooze or changed the wrong task", tasks)
	}
}
