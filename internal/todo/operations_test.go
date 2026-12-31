package todo

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestStoreValidation(t *testing.T) {
	s := testStore(t)
	orig := saveTask(t, s, Task{Title: strings.Repeat("时", 200)})
	for _, invalid := range []Task{
		{Title: "\t "}, {Title: orig.Title + "字"}, {Title: "A\x00"}, {Title: "A", Category: " "},
		{Title: "A", Notes: strings.Repeat("a", 10001)}, {Title: "A", Priority: -1},
		{Title: "A", Priority: 3}, {Title: "A", Due: atMillis(-1)}, {Title: "A", Due: atMillis(math.MaxInt64)},
		{Title: "A", Repeat: "monthly"}, {Title: "A", Repeat: "daily"},
		{Title: "A", Due: atMillis(42), Repeat: "interval", IntervalMinutes: 525601},
	} {
		invalid.ID = orig.ID
		if _, err := s.Save(invalid); err == nil {
			t.Fatal("invalid task accepted", invalid)
		}
	}
	if !reflect.DeepEqual(s.Tasks(), []Task{orig}) {
		t.Fatal("validation failures modified the task")
	}
}

func TestStorePendingRestartDismissAndSnooze(t *testing.T) {
	s := testStore(t)
	now := s.now().UnixMilli()
	saveTask(t, s, Task{Title: "无提醒"})
	b := saveTask(t, s, Task{Title: "取件", Due: atMillis(now + 500)})
	a := saveTask(t, s, Task{Title: "上课", Due: &now})
	if len(s.Pending(now-1)) != 0 || !reflect.DeepEqual(s.Pending(now), []Task{a}) {
		t.Fatal("wrong alarm boundary")
	}
	s = reopenTestStore(t, s.path)
	if !reflect.DeepEqual(s.Pending(now+500), []Task{a, b}) {
		t.Fatal("alarms lost or out of order")
	}
	if _, err := s.Dismiss(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Toggle(b.ID); err != nil {
		t.Fatal(err)
	}
	s = reopenTestStore(t, s.path)
	if len(s.Pending(now+500)) != 0 {
		t.Fatal("should not alarm on a dismissed or completed task")
	}
	if _, err := s.Snooze(b.ID, 5); err == nil {
		t.Fatal("completed task snoozed")
	}
	a.Title = "看书"
	if !saveTask(t, s, a).Dismissed {
		t.Fatal("editing a title rearmed an alarm")
	}
	a.Due = atMillis(now - 5000)
	if saveTask(t, s, a).Dismissed {
		t.Fatal("rescheduling did not rearm alarm")
	}
	for _, m := range []int{5, 10, 30} {
		if _, err := s.Dismiss(a.ID); err != nil {
			t.Fatal(err)
		}
		task, err := s.Snooze(a.ID, m)
		due := now + int64(m)*60000
		if err != nil || task.Dismissed || *task.Due != due || len(s.Pending(due-1)) != 0 || len(s.Pending(due)) != 1 {
			t.Fatal(task, err)
		}
	}
	if _, err := s.Snooze(a.ID, 1); err == nil {
		t.Fatal("invalid snooze accepted")
	}
}

func TestStoreEditWhileReminderChanges(t *testing.T) {
	for _, action := range []string{"snooze", "dismiss", "skip", "complete", "change interval"} {
		t.Run(action, func(t *testing.T) {
			s := testStore(t)
			initial := Task{Title: "喝水", Due: atMillis(s.now().UnixMilli())}
			if action == "skip" || action == "change interval" {
				initial.Repeat, initial.IntervalMinutes = "interval", 15
			}
			original := saveTask(t, s, initial)
			var updated Task
			var err error
			switch action {
			case "snooze":
				updated, err = s.Snooze(original.ID, 5)
			case "dismiss", "skip":
				updated, err = s.Dismiss(original.ID)
			case "complete":
				updated, err = s.Toggle(original.ID)
			case "change interval":
				updated = original.copy()
				updated.IntervalMinutes = 45
				updated, err = s.SaveEdit(updated, &original)
			}
			if err != nil {
				t.Fatal(err)
			}
			edit := original.copy()
			edit.Title, edit.Notes, edit.Priority = "散步", "楼下", 2
			edit.Due = atMillis(*original.Due + 10000)
			if _, err := s.SaveEdit(edit, &original); err == nil || !reflect.DeepEqual(s.Tasks(), []Task{updated}) {
				t.Fatal("conflicting edit overwrote the latest state")
			}
			edit.Due = atMillis(*original.Due)
			got, err := s.SaveEdit(edit, &original)
			updated.Title, updated.Notes, updated.Priority = edit.Title, edit.Notes, edit.Priority
			if err != nil || !reflect.DeepEqual(got, updated) ||
				!reflect.DeepEqual(reopenTestStore(t, s.path).Tasks(), []Task{updated}) {
				t.Fatal("text edit lost newer reminder state", got, err)
			}
		})
	}
}

func TestStoreCompletedTaskScheduleIsReadOnly(t *testing.T) {
	s := testStore(t)
	task := saveTask(t, s, Task{Title: "预约"})
	done, err := s.Toggle(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	edit := done.copy()
	edit.Due = atMillis(s.now().UnixMilli())
	for _, original := range []*Task{nil, &done} {
		if _, err := s.SaveEdit(edit, original); err == nil || !reflect.DeepEqual(s.Tasks(), []Task{done}) {
			t.Fatal("scheduled a completed task")
		}
	}
}
