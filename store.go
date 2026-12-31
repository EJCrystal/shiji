package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Task timestamps are Unix milliseconds. A nil Due means no alarm.
type Task struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Notes           string `json:"notes"`
	Category        string `json:"category"`
	Priority        int    `json:"priority"`
	Due             *int64 `json:"due"`
	Repeat          string `json:"repeat"`
	IntervalMinutes int    `json:"intervalMinutes"`
	Created         int64  `json:"created"`
	Completed       *int64 `json:"completed"`
	Dismissed       bool   `json:"dismissed"`
}

type storedTask struct {
	Task
	// Snoozing changes Due, never the calendar series or its current occurrence.
	Anchor    *int64 `json:"anchor"`
	Scheduled *int64 `json:"scheduled"`
	Spawned   bool   `json:"spawned"`
}

type storeData struct {
	Version  int            `json:"version"`
	Tasks    []storedTask   `json:"tasks"`
	Settings map[string]any `json:"settings"`
}

// A single application instance owns the file. The main window, floating
// window and reminder loop may access this store concurrently.
type Store struct {
	mu        sync.RWMutex
	path      string
	now       func() time.Time
	data      storeData
	saved     bool
	Recovered bool
}

var errStoreVersion = errors.New("数据文件版本不兼容，请使用对应版本的时记打开")

func NewStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	s := &Store{path: path, now: time.Now, data: storeData{1, []storedTask{}, map[string]any{}}}
	raw, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if !missing {
		if err != nil {
			return nil, err
		}
		if s.data, err = decodeStore(raw); err == nil {
			return s.finishLoad()
		} else if errors.Is(err, errStoreVersion) {
			return nil, err
		}
	}

	backup, readErr := os.ReadFile(path + ".bak")
	if missing && errors.Is(readErr, os.ErrNotExist) {
		return s, nil
	}
	if readErr != nil {
		return nil, fmt.Errorf("无法读取待办数据（%v），备份不可用：%w", err, readErr)
	}
	if s.data, err = decodeStore(backup); err != nil {
		return nil, fmt.Errorf("待办数据和备份均无法读取，原文件已保留：%w", err)
	}
	if !missing {
		damaged := fmt.Sprintf("%s.damaged-%d", path, time.Now().UnixNano())
		if err := writeSnapshot(damaged, raw); err != nil {
			return nil, err
		}
	}
	if err := writeSnapshot(path, backup); err != nil {
		return nil, err
	}
	s.Recovered = true
	return s.finishLoad()
}

func (s *Store) finishLoad() (*Store, error) {
	s.saved = true
	// Older versions silenced an entire series on dismissal. Persist the
	// next occurrence once so restarting after its deadline still alerts.
	now := s.now()
	resumed := make(map[int]storedTask)
	for i, t := range s.data.Tasks {
		if t.Dismissed && t.Completed == nil && t.Repeat != "none" {
			// A series at the end of the supported calendar has no next date.
			if err := t.advance(now); err == nil {
				resumed[i] = t
			}
		}
	}
	if len(resumed) > 0 {
		_, err := s.change(func(d *storeData) (Task, error) {
			for i, task := range resumed {
				d.Tasks[i] = task
			}
			return Task{}, nil
		})
		if err != nil {
			return nil, fmt.Errorf("无法恢复重复提醒：%w", err)
		}
	}
	return s, nil
}

func decodeStore(raw []byte) (storeData, error) {
	var d storeData
	err := json.Unmarshal(raw, &d)
	// A future schema may use a different shape for tasks or settings.
	// Never overwrite it with this version's backup.
	if d.Version > 1 {
		return d, errStoreVersion
	}
	if err != nil || !utf8.Valid(raw) || d.Version != 1 || d.Tasks == nil || d.Settings == nil {
		return d, errors.New("文件格式无效")
	}
	seen := make(map[string]bool)
	for i := range d.Tasks {
		t := &d.Tasks[i]
		if t.ID == "" || seen[t.ID] || !validMillis(t.Created) ||
			(t.Completed != nil && !validMillis(*t.Completed)) ||
			(t.Due == nil) != (t.Scheduled == nil) || (t.Due == nil) != (t.Anchor == nil) ||
			(t.Due != nil && (!validMillis(*t.Scheduled) || !validMillis(*t.Anchor))) {
			return d, errors.New("待办记录损坏")
		}
		seen[t.ID] = true
		if err := t.validate(); err != nil {
			return d, err
		}
		// Older versions kept the series flag on restored occurrences.
		if t.Completed == nil && t.Spawned {
			t.restore()
		}
	}
	return d, nil
}

func writeSnapshot(path string, raw []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".shiji-*") // 0600, same filesystem as destination
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if parent, err := os.Open(dir); err == nil {
		_ = parent.Sync()
		_ = parent.Close()
	}
	return nil
}

// Records are immutable after commit. Replace fields instead of mutating
// timestamp pointers or nested settings. A failed disk write leaves the
// previous in-memory state intact, including any repeating task's successor.
func (s *Store) change(edit func(*storeData) (Task, error)) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.data
	next.Tasks = append([]storedTask{}, s.data.Tasks...)
	task, err := edit(&next)
	if err != nil {
		return Task{}, err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return Task{}, err
	}
	if s.saved {
		previous, err := json.Marshal(s.data)
		if err != nil {
			return Task{}, err
		}
		if err = writeSnapshot(s.path+".bak", previous); err != nil {
			return Task{}, err
		}
	}
	if err := writeSnapshot(s.path, raw); err != nil {
		return Task{}, err
	}
	if !s.saved {
		// The first commit has no previous snapshot. Seed the backup, too.
		_ = writeSnapshot(s.path+".bak", raw)
	}
	s.data, s.saved = next, true
	return task.copy(), nil
}

func validMillis(ms int64) bool { return ms >= 0 && ms <= 253402127999999 }

func (t *Task) validate() error {
	t.Title = strings.TrimSpace(t.Title)
	t.Category = strings.TrimSpace(t.Category)
	for _, f := range []struct {
		label, text string
		limit       int
	}{{"标题", t.Title, 200}, {"分类", t.Category, 64}, {"备注", t.Notes, 10000}} {
		if !utf8.ValidString(f.text) || strings.ContainsRune(f.text, 0) || (f.text == "" && f.label != "备注") {
			return fmt.Errorf("请输入有效的%s", f.label)
		}
		if utf8.RuneCountInString(f.text) > f.limit {
			return fmt.Errorf("%s不能超过 %d 字", f.label, f.limit)
		}
	}
	if t.Priority < 0 || t.Priority > 2 {
		return errors.New("优先级无效")
	}
	if t.Due != nil && !validMillis(*t.Due) {
		return errors.New("提醒时间超出范围")
	}
	switch t.Repeat {
	case "none", "daily", "weekdays", "weekly", "hourly", "interval":
	default:
		return errors.New("重复方式无效")
	}
	if t.Repeat != "none" && t.Due == nil {
		return errors.New("请先为重复待办设置提醒时间")
	}
	if t.IntervalMinutes < 1 || t.IntervalMinutes > 525600 {
		return errors.New("重复间隔应为 1 到 525600 分钟")
	}
	return nil
}

func (t Task) copy() Task {
	if t.Due != nil {
		ms := *t.Due
		t.Due = &ms
	}
	if t.Completed != nil {
		ms := *t.Completed
		t.Completed = &ms
	}
	return t
}

func (s *Store) Tasks() []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tasks := make([]Task, len(s.data.Tasks))
	for i, row := range s.data.Tasks {
		tasks[i] = row.Task.copy()
	}
	return tasks
}

func (s *Store) Pending(now int64) []Task {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Task{}
	for i := len(s.data.Tasks) - 1; i >= 0; i-- {
		t := s.data.Tasks[i].Task
		if t.Completed == nil && !t.Dismissed && t.Due != nil && *t.Due <= now {
			out = append(out, t.copy())
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return *out[i].Due < *out[j].Due })
	return out
}

func (d *storeData) find(id string) (int, error) {
	for i := range d.Tasks {
		if d.Tasks[i].ID == id {
			return i, nil
		}
	}
	return -1, errors.New("找不到这条待办，可能已被删除")
}

func (d *storeData) insert(t Task, now int64, anchor *int64) (Task, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Task{}, err
	}
	t.ID = fmt.Sprintf("%x", id)
	t.Created, t.Completed, t.Dismissed = now, nil, false
	row := storedTask{Task: t, Scheduled: t.Due, Anchor: anchor}
	d.Tasks = append([]storedTask{row}, d.Tasks...)
	return t, nil
}

func (s *Store) Save(input Task) (Task, error) {
	return s.SaveEdit(input, nil)
}

func sameTime(a, b *int64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func sameSchedule(a, b Task) bool {
	return sameTime(a.Due, b.Due) && a.Repeat == b.Repeat &&
		(a.Repeat != "interval" || a.IntervalMinutes == b.IntervalMinutes)
}

// Apply the weekday rule to the first manually scheduled reminder as well.
// Snoozing an existing Friday reminder into Saturday remains possible.
func (t *Task) startOnWeekday(loc *time.Location) error {
	if t.Repeat != "weekdays" {
		return nil
	}
	due := time.UnixMilli(*t.Due).In(loc)
	for due.Weekday() == time.Saturday || due.Weekday() == time.Sunday {
		due = due.AddDate(0, 0, 1)
	}
	ms := due.UnixMilli()
	if !validMillis(ms) {
		return errors.New("下一个工作日超出提醒时间范围")
	}
	t.Due = &ms
	return nil
}

// SaveEdit compares the editor's opening snapshot with the current task under
// the write lock. Text edits must not undo actions taken in the alarm window.
func (s *Store) SaveEdit(input Task, original *Task) (Task, error) {
	t := input.copy()
	if original != nil && (original.ID == "" || original.ID != t.ID) {
		return Task{}, errors.New("待办信息不匹配，请重新打开编辑窗口")
	}
	if t.Category == "" {
		t.Category = "个人"
	}
	if t.Repeat == "" {
		t.Repeat = "none"
	}
	if t.IntervalMinutes == 0 {
		t.IntervalMinutes = 60
	}
	if err := t.validate(); err != nil {
		return Task{}, err
	}
	return s.change(func(d *storeData) (Task, error) {
		if t.ID == "" {
			now := s.now()
			if err := t.startOnWeekday(now.Location()); err != nil {
				return Task{}, err
			}
			return d.insert(t, now.UnixMilli(), t.Due)
		}
		i, err := d.find(t.ID)
		if err != nil {
			return Task{}, err
		}
		old := &d.Tasks[i]
		if original != nil {
			if sameSchedule(t, *original) {
				t.Due, t.Repeat, t.IntervalMinutes = old.Due, old.Repeat, old.IntervalMinutes
			} else if !sameSchedule(old.Task, *original) || !sameTime(old.Completed, original.Completed) ||
				old.Dismissed != original.Dismissed {
				return Task{}, errors.New("编辑期间提醒或完成状态已变化，请重新打开待办后再修改提醒")
			}
		}
		if !sameSchedule(t, old.Task) {
			if old.Completed != nil {
				return Task{}, errors.New("请先恢复已完成的待办，再修改提醒")
			}
			if err := t.startOnWeekday(s.now().Location()); err != nil {
				return Task{}, err
			}
		}
		t.Created, t.Completed, t.Dismissed = old.Created, old.Completed, old.Dismissed
		if !sameTime(old.Due, t.Due) {
			old.Scheduled, old.Anchor, t.Dismissed = t.Due, t.Due, false
		} else if t.Repeat != old.Repeat {
			old.Anchor, t.Dismissed = old.Scheduled, false
		}
		old.Task = t
		return t, nil
	})
}

func (s *Store) Delete(id string) error {
	_, err := s.change(func(d *storeData) (Task, error) {
		i, err := d.find(id)
		if err == nil {
			d.Tasks = append(d.Tasks[:i], d.Tasks[i+1:]...)
		}
		return Task{}, err
	})
	return err
}

// Skip missed intervals. Daily / weekly repeats follow the original local
// wall clock across daylight-saving transitions, even after snoozing.
func nextOccurrence(t storedTask, now time.Time) (int64, error) {
	start := *t.Scheduled
	after := max(now.UnixMilli(), start)
	var due int64
	if t.Repeat == "hourly" || t.Repeat == "interval" {
		period := int64(t.IntervalMinutes) * 60000
		if t.Repeat == "hourly" {
			period = 3600000
		}
		due = start + ((after-start)/period+1)*period
	} else {
		loc := now.Location()
		base := time.UnixMilli(*t.Anchor).In(loc)
		day := func(local time.Time) int64 {
			y, m, d := local.Date()
			return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
		}
		days := int(day(time.UnixMilli(after).In(loc)) - day(base))
		step := 1
		if t.Repeat == "weekly" {
			step = 7
		}
		for n := max(1, days/step) * step; ; n += step {
			candidate := base.AddDate(0, 0, n)
			// If a clock jumps from 02:00 to 03:00, 02:30 should fire at
			// 03:30 on that date. The next day will resume at 02:30.
			if candidate.Hour()*60+candidate.Minute() < base.Hour()*60+base.Minute() {
				_, before := candidate.Zone()
				_, later := candidate.Add(24 * time.Hour).Zone()
				if later > before {
					candidate = candidate.Add(time.Duration(later-before) * time.Second)
				}
			}
			if t.Repeat == "weekdays" && (candidate.Weekday() == time.Saturday || candidate.Weekday() == time.Sunday) {
				continue
			}
			due = candidate.UnixMilli()
			if due > after {
				break
			}
		}
	}
	if !validMillis(due) {
		return 0, errors.New("下次重复时间超出范围")
	}
	return due, nil
}

// The successor owns the series. Restore just this occurrence, so an
// explicitly chosen repeat rule can start a new series from its visible due date.
func (t *storedTask) restore() {
	t.Completed = nil
	if t.Spawned {
		t.Repeat, t.Spawned = "none", false
		t.Scheduled, t.Anchor = t.Due, t.Due
	}
}

func (t *storedTask) advance(now time.Time) error {
	due, err := nextOccurrence(*t, now)
	if err != nil {
		return err
	}
	t.Due, t.Scheduled, t.Dismissed = &due, &due, false
	return nil
}

func (s *Store) Toggle(id string) (Task, error) {
	return s.change(func(d *storeData) (Task, error) {
		i, err := d.find(id)
		if err != nil {
			return Task{}, err
		}
		t := &d.Tasks[i]
		if t.Completed != nil {
			t.restore()
			return t.Task, nil
		}
		now := s.now()
		ms := now.UnixMilli()
		t.Completed = &ms
		if t.Repeat != "none" {
			due, err := nextOccurrence(*t, now)
			if err != nil {
				return Task{}, err
			}
			next := t.Task
			next.Due = &due
			t.Spawned = true
			if _, err := d.insert(next, ms, t.Anchor); err != nil {
				return Task{}, err
			}
		}
		return t.Task, nil
	})
}

func (s *Store) Snooze(id string, minutes int) (Task, error) {
	return s.change(func(d *storeData) (Task, error) {
		if minutes != 5 && minutes != 10 && minutes != 30 {
			return Task{}, errors.New("可延后 5、10 或 30 分钟")
		}
		i, err := d.find(id)
		if err != nil {
			return Task{}, err
		}
		t := &d.Tasks[i]
		if t.Completed != nil {
			return Task{}, errors.New("已完成的待办不能延后提醒")
		}
		due := s.now().Add(time.Duration(minutes) * time.Minute).UnixMilli()
		if t.Scheduled == nil {
			t.Scheduled, t.Anchor = &due, &due
		}
		t.Due, t.Dismissed = &due, false
		return t.Task, nil
	})
}

func (s *Store) Dismiss(id string) (Task, error) {
	return s.change(func(d *storeData) (Task, error) {
		i, err := d.find(id)
		if err != nil {
			return Task{}, err
		}
		t := &d.Tasks[i]
		if t.Due == nil || t.Completed != nil {
			return Task{}, errors.New("此待办没有待处理的提醒")
		}
		if t.Repeat != "none" {
			if err := t.advance(s.now()); err != nil {
				return Task{}, err
			}
			return t.Task, nil
		}
		t.Dismissed = true
		return t.Task, nil
	})
}

func (s *Store) Settings() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, _ := json.Marshal(s.data.Settings)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s *Store) SetSettings(patch map[string]any) error {
	raw, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	var updates map[string]any
	if err := json.Unmarshal(raw, &updates); err != nil {
		return err
	}
	_, err = s.change(func(d *storeData) (Task, error) {
		settings := make(map[string]any, len(d.Settings)+len(updates))
		for k, v := range d.Settings {
			settings[k] = v
		}
		for k, v := range updates {
			settings[k] = v
		}
		d.Settings = settings
		return Task{}, nil
	})
	return err
}
