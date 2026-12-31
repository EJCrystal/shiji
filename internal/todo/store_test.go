package todo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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
	s, err := OpenWithClock(path, func() time.Time {
		return time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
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

func TestStoreV1RoundTrip(t *testing.T) {
	// Keep a literal snapshot independent of the Go types and JSON tags.
	const snapshot = `{
		"version": 1,
		"tasks": [{
			"id": "water", "title": "喝水", "notes": "休息一下", "category": "个人",
			"priority": 2, "due": 1800000300000, "repeat": "interval", "intervalMinutes": 15,
			"created": 1799999900000, "completed": null, "dismissed": false,
			"anchor": 1800000000000, "scheduled": 1800000000000, "spawned": false
		}],
		"settings": {"widget": true, "sound": false}
	}`
	path := filepath.Join(t.TempDir(), "tasks.json")
	if err := os.WriteFile(path, []byte(snapshot), 0600); err != nil {
		t.Fatal(err)
	}
	s := reopenTestStore(t, path)
	if err := s.SetSettings(map[string]any{"widget": true}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var before, after any
	if err := json.Unmarshal([]byte(snapshot), &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("v1 data changed on rewrite: %s", raw)
	}
}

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

func TestStoreResumeLegacyDismissedRepeat(t *testing.T) {
	s := testStore(t)
	past := s.now().Add(-90 * time.Minute)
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
	if _, err := Open(s.path); err == nil {
		t.Fatal("unrecoverable data silently overwritten")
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

func TestStoreKeepsNewerSchema(t *testing.T) {
	s := testStore(t)
	saveTask(t, s, Task{Title: "书"})
	newer := `{"version":2,"tasks":{}}`
	if err := os.WriteFile(s.path, []byte(newer), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s.path); err == nil {
		t.Fatal("future schema accepted")
	}
	if raw, err := os.ReadFile(s.path); err != nil || string(raw) != newer {
		t.Fatal("a newer dataset was overwritten", err)
	}
}
