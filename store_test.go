package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func testStore(t *testing.T) *Store {
	t.Helper()
	return reopenTestStore(t, filepath.Join(t.TempDir(), "data", "tasks.json"))
}

func reopenTestStore(t *testing.T, path string) *Store {
	t.Helper()
	s, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC) }
	return s
}

func saveTask(t *testing.T, s *Store, input Task) Task {
	t.Helper()
	task, err := s.Save(input)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func atMillis(v int64) *int64 { return &v }

func TestStoreCRUDAndSnapshots(t *testing.T) {
	s := testStore(t)
	now := s.now().UnixMilli()
	if s.Tasks() == nil || s.Pending(now) == nil || s.Settings() == nil {
		t.Fatal("empty arrays and settings must not be null")
	}
	a := saveTask(t, s, Task{Title: "  去图书馆  ", Dismissed: true, Completed: &now})
	if a.ID == "" || a.Title != "去图书馆" || a.Category != "个人" || a.Completed != nil || a.Dismissed ||
		a.Created != now || a.Repeat != "none" || a.IntervalMinutes != 60 {
		t.Fatal(a)
	}
	input := Task{Title: "配眼镜", Notes: "左眼\n右眼", Due: atMillis(now), Priority: 2}
	b := saveTask(t, s, input)
	*input.Due = -10
	*b.Due = -20
	*s.Pending(now)[0].Due = -30
	*s.Tasks()[0].Due = -40
	if *s.Tasks()[0].Due != now {
		t.Fatal("external mutation leaked into store")
	}
	b = s.Tasks()[0]
	b.Category, b.Dismissed, b.Completed = "外出", true, &now
	b = saveTask(t, s, b)
	if b.Category != "外出" || b.Dismissed || b.Completed != nil || !reflect.DeepEqual(s.Tasks(), []Task{b, a}) {
		t.Fatal(s.Tasks())
	}
	if err := s.Delete(b.ID); err != nil {
		t.Fatal(err)
	}
	s = reopenTestStore(t, s.path)
	if !reflect.DeepEqual(s.Tasks(), []Task{a}) {
		t.Fatal(s.Tasks())
	}
	if _, err := s.Save(b); err == nil || s.Delete(b.ID) == nil {
		t.Fatal("unknown IDs should not create or delete tasks")
	}
	for _, path := range []string{s.path, s.path + ".bak"} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("private data file permissions", info, err)
		}
	}
}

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

func TestStoreResumeLegacyDismissedRepeat(t *testing.T) {
	s := testStore(t)
	past := time.Now().Add(-90 * time.Minute)
	task := saveTask(t, s, Task{Title: "休息", Repeat: "hourly", Due: atMillis(past.UnixMilli())})
	s.data.Tasks[0].Dismissed = true // legacy v1 entry
	raw, err := json.Marshal(s.data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s = reopenTestStore(t, s.path)
	want := past.Add(2 * time.Hour).UnixMilli()
	if got := s.Tasks()[0]; got.ID != task.ID || got.Dismissed || *got.Due != want || len(s.Pending(want)) != 1 {
		t.Fatal("missing resumed series", got)
	}
	raw, err = os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if saved, err := decodeStore(raw); err != nil || saved.Tasks[0].Dismissed || *saved.Tasks[0].Due != want {
		t.Fatal("resumed reminder must be persisted before the next restart", saved, err)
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

func TestStoreRecoveryAndRollback(t *testing.T) {
	s := testStore(t)
	task := saveTask(t, s, Task{Title: "演示", Due: atMillis(s.now().UnixMilli()), Repeat: "daily"})
	if err := os.Remove(s.path + ".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.path+".bak", 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Toggle(task.ID); err == nil || !reflect.DeepEqual(s.Tasks(), []Task{task}) {
		t.Fatal("failed write committed a partial change")
	}
	if err := os.Remove(s.path + ".bak"); err != nil {
		t.Fatal(err)
	}
	saveTask(t, s, Task{Title: "第二项"})
	if err := os.WriteFile(s.path, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	s = reopenTestStore(t, s.path)
	if !s.Recovered || !reflect.DeepEqual(s.Tasks(), []Task{task}) {
		t.Fatal("recovery failed")
	}
	if bad, _ := filepath.Glob(s.path + ".damaged-*"); len(bad) != 1 {
		t.Fatal("damaged original not preserved")
	}
	for _, path := range []string{s.path, s.path + ".bak"} {
		if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := NewStore(s.path); err == nil {
		t.Fatal("unrecoverable data silently overwritten")
	}
}

func TestStoreSettings(t *testing.T) {
	s := testStore(t)
	flags := map[string]any{"sound": false, "window": map[string]any{"position": []int{2, 3}}}
	if err := s.SetSettings(flags); err != nil {
		t.Fatal(err)
	}
	flags["window"].(map[string]any)["position"] = 4
	s.Settings()["window"].(map[string]any)["position"] = 5
	if err := s.SetSettings(map[string]any{"sound": true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSettings(map[string]any{"sound": false, "opacity": math.NaN()}); err == nil {
		t.Fatal("invalid settings accepted")
	}
	s = reopenTestStore(t, s.path)
	raw, _ := json.Marshal(s.Settings())
	if string(raw) != `{"sound":true,"window":{"position":[2,3]}}` {
		t.Fatal(string(raw))
	}
}

func TestStoreConcurrentAccess(t *testing.T) {
	s := testStore(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Save(Task{Title: "并发测试"}); err != nil {
				t.Error(err)
			}
			s.Pending(s.now().UnixMilli())
			s.Tasks()
			s.Settings()
		}()
	}
	wg.Wait()
	if len(reopenTestStore(t, s.path).Tasks()) != 8 {
		t.Fatal("missed concurrent changes")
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

func TestStoreKeepsNewerSchema(t *testing.T) {
	s := testStore(t)
	saveTask(t, s, Task{Title: "书"})
	newer := `{"version":2,"tasks":{}}`
	if err := os.WriteFile(s.path, []byte(newer), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(s.path); err == nil {
		t.Fatal("future schema accepted")
	}
	if raw, err := os.ReadFile(s.path); err != nil || string(raw) != newer {
		t.Fatal("a newer dataset was overwritten", err)
	}
}
