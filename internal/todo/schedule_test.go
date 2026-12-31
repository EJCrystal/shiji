package todo

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestStoreFirstWeekday(t *testing.T) {
	s := testStore(t)
	loc := time.FixedZone("UTC+8", 8*3600)
	friday := time.Date(2027, 1, 1, 23, 58, 0, 0, loc)
	s.now = func() time.Time { return friday }
	saturday := friday.Add(5 * time.Minute).UnixMilli()
	monday := time.Date(2027, 1, 4, 0, 3, 0, 0, loc).UnixMilli()
	task := saveTask(t, s, Task{Title: "晨跑", Repeat: "weekdays", Due: &saturday})
	if *task.Due != monday {
		t.Fatal("weekend reminder did not shift to local Monday", task)
	}
	task.Due = atMillis(friday.UnixMilli())
	saveTask(t, s, task)
	snoozed, err := s.Snooze(task.ID, 5)
	if err != nil || *snoozed.Due != saturday {
		t.Fatal("Friday snooze should be allowed into Saturday", snoozed, err)
	}
	edit := snoozed.copy()
	edit.Title = "散步"
	if got, err := s.SaveEdit(edit, &snoozed); err != nil || *got.Due != saturday {
		t.Fatal("editing text changed an existing snooze", got, err)
	}
	edit.Due = atMillis(saturday + 86400000)
	if got := saveTask(t, s, edit); *got.Due != monday {
		t.Fatal("edited Sunday schedule did not shift to Monday", got)
	}
}

func TestStoreRecurringUndoAcrossRestart(t *testing.T) {
	s := testStore(t)
	now := time.Date(2027, 1, 1, 23, 55, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	task := saveTask(t, s, Task{Title: "值班", Due: atMillis(now.UnixMilli()), Repeat: "weekdays", Category: "工作"})
	if _, err := s.Snooze(task.ID, 30); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Minute)
	if _, err := s.Toggle(task.ID); err != nil {
		t.Fatal(err)
	}
	s = reopenTestStore(t, s.path)
	s.now = func() time.Time { return now }
	for range 2 {
		if _, err := s.Toggle(task.ID); err != nil {
			t.Fatal(err)
		}
	}
	all := s.Tasks()
	if len(all) != 2 || all[0].Completed != nil || all[1].Completed == nil ||
		*all[0].Due != time.Date(2027, 1, 4, 23, 55, 0, 0, time.UTC).UnixMilli() || all[0].Category != "工作" {
		t.Fatal(all)
	}
}

func TestStoreNewSeriesAfterRestore(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		s := testStore(t)
		now := s.now()
		first := saveTask(t, s, Task{Title: "读书", Repeat: "daily", Due: atMillis(now.UnixMilli())})
		if _, err := s.Snooze(first.ID, 5); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Toggle(first.ID); err != nil {
			t.Fatal(err)
		}
		if legacy {
			// In the previous file format restoring only cleared Completed.
			s.data.Tasks[1].Completed = nil
			raw, err := json.Marshal(s.data)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.path, raw, 0600); err != nil {
				t.Fatal(err)
			}
		} else if _, err := s.Toggle(first.ID); err != nil {
			t.Fatal(err)
		}
		s = reopenTestStore(t, s.path)
		next, restored := s.Tasks()[0], s.Tasks()[1]
		if restored.Repeat != "none" || restored.Completed != nil || next.Repeat != "daily" {
			t.Fatal("restored occurrence still claims the existing series", restored, next)
		}
		if err := s.Delete(next.ID); err != nil {
			t.Fatal(err)
		}
		edit := restored.copy()
		edit.Repeat = "weekly"
		if _, err := s.SaveEdit(edit, &restored); err != nil {
			t.Fatal(err)
		}
		s = reopenTestStore(t, s.path)
		s.now = func() time.Time { return now.Add(5 * time.Minute) }
		afterSkip, err := s.Dismiss(restored.ID)
		if err != nil || afterSkip.Dismissed || *afterSkip.Due != *restored.Due+7*86400000 {
			t.Fatal("new rule did not advance from the restored time", afterSkip, err)
		}
		if _, err := s.Toggle(restored.ID); err != nil {
			t.Fatal(err)
		}
		all := s.Tasks()
		if len(all) != 2 || all[0].Repeat != "weekly" || *all[0].Due != *restored.Due+14*86400000 {
			t.Fatal("new series stopped after completion", all)
		}
	}
}

func TestStoreDismissRecurring(t *testing.T) {
	s := testStore(t)
	now := time.Date(2027, 1, 1, 23, 55, 0, 0, time.UTC) // Friday
	s.now = func() time.Time { return now }
	original := saveTask(t, s, Task{Title: "值班", Repeat: "weekdays", Due: atMillis(now.UnixMilli())})
	if _, err := s.Snooze(original.ID, 30); err != nil {
		t.Fatal(err)
	}
	now = now.Add(30 * time.Minute)
	next, err := s.Dismiss(original.ID)
	monday := time.Date(2027, 1, 4, 23, 55, 0, 0, time.UTC).UnixMilli()
	if err != nil || next.ID != original.ID || next.Dismissed || next.Completed != nil || *next.Due != monday {
		t.Fatal("dismissal should skip this occurrence and retain the original clock", next, err)
	}
	s = reopenTestStore(t, s.path)
	if !reflect.DeepEqual(s.Tasks(), []Task{next}) || len(s.Pending(monday-1)) != 0 ||
		!reflect.DeepEqual(s.Pending(monday), []Task{next}) ||
		*s.data.Tasks[0].Anchor != *original.Due || *s.data.Tasks[0].Scheduled != monday {
		t.Fatal("rescheduled reminder lost on restart", s.Tasks())
	}
	// A restored occurrence must not create a second series on dismissal.
	s.now = func() time.Time { return time.UnixMilli(monday).UTC() }
	for range 2 {
		if _, err := s.Toggle(next.ID); err != nil {
			t.Fatal(err)
		}
	}
	successor := s.Tasks()[0]
	if _, err := s.Dismiss(next.ID); err != nil {
		t.Fatal(err)
	}
	tasks := reopenTestStore(t, s.path).Tasks()
	if len(tasks) != 2 || !reflect.DeepEqual(tasks[0], successor) || !tasks[1].Dismissed || *tasks[1].Due != monday {
		t.Fatal("restored occurrence reactivated a second series", tasks)
	}
}

func TestStoreRepeatSkipsMissedDates(t *testing.T) {
	s := testStore(t)
	now := s.now()
	for _, tc := range []struct {
		repeat    string
		due, next time.Time
	}{
		{"daily", now.AddDate(0, 0, -1), now.AddDate(0, 0, 1)},
		{"daily", now.AddDate(-2, 0, 0).Add(17 * time.Millisecond), now.Add(17 * time.Millisecond)},
		{"weekly", now.AddDate(0, 0, -21).Add(-time.Hour), now.AddDate(0, 0, 7).Add(-time.Hour)},
		{"weekly", now.AddDate(0, 0, 1), now.AddDate(0, 0, 8)},
		{"hourly", now.Add(-3 * time.Hour), now.Add(time.Hour)},
		{"interval", now.Add(-time.Hour), now.Add(15 * time.Minute)},
	} {
		task := saveTask(t, s, Task{Title: "读书", Due: atMillis(tc.due.UnixMilli()), Repeat: tc.repeat, IntervalMinutes: 15})
		if _, err := s.Toggle(task.ID); err != nil || *s.Tasks()[0].Due != tc.next.UnixMilli() {
			t.Fatal(tc, err, s.Tasks()[0])
		}
	}
}

func TestStoreRepeatDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	for _, tc := range []struct {
		month              time.Month
		day, hour, elapsed int
	}{
		{time.March, 7, 9, 23}, {time.March, 7, 2, 24}, {time.October, 31, 9, 25},
	} {
		s := testStore(t)
		now := time.Date(2026, tc.month, tc.day, tc.hour, 30, 0, 0, loc)
		s.now = func() time.Time { return now }
		task := saveTask(t, s, Task{Title: "读书", Due: atMillis(now.UnixMilli()), Repeat: "daily"})
		if _, err := s.Toggle(task.ID); err != nil || *s.Tasks()[0].Due != now.Add(time.Duration(tc.elapsed)*time.Hour).UnixMilli() {
			t.Fatal(tc, err)
		}
		expected := now.AddDate(0, 0, 2)
		now = now.Add(time.Duration(tc.elapsed) * time.Hour)
		if _, err := s.Toggle(s.Tasks()[0].ID); err != nil || *s.Tasks()[0].Due != expected.UnixMilli() {
			t.Fatal("lost original local clock after DST", tc, err)
		}
	}
}

func TestStoreChangingRepeatResetsWeekday(t *testing.T) {
	s := testStore(t)
	a := saveTask(t, s, Task{Title: "例会", Repeat: "daily", Due: atMillis(s.now().UnixMilli())})
	if _, err := s.Toggle(a.ID); err != nil {
		t.Fatal(err)
	}
	b := s.Tasks()[0]
	b.Repeat = "weekly"
	saveTask(t, s, b)
	if _, err := s.Toggle(b.ID); err != nil || *s.Tasks()[0].Due != *b.Due+7*86400000 {
		t.Fatal("weekly rule used earlier series's weekday", err)
	}
}
