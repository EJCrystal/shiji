// Package todo manages tasks, reminder schedules and their on-disk snapshots.
package todo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unicode/utf8"

	"shiji/internal/atomicfile"
)

type storeData struct {
	Version  int            `json:"version"`
	Tasks    []storedTask   `json:"tasks"`
	Settings map[string]any `json:"settings"`
}

// Store owns a task file for one application instance. Its methods are safe
// to call concurrently from the desktop windows and reminder loop.
type Store struct {
	mu        sync.RWMutex
	path      string
	now       func() time.Time
	data      storeData
	saved     bool
	Recovered bool
}

var errStoreVersion = errors.New("数据文件版本不兼容，请使用对应版本的时记打开")

// Open loads a task file, recovering from its backup when necessary.
func Open(path string) (*Store, error) {
	return OpenWithClock(path, time.Now)
}

// OpenWithClock uses now for task timestamps and scheduling, including
// the resumption of legacy recurring reminders on startup.
func OpenWithClock(path string, now func() time.Time) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	s := &Store{path: path, now: now, data: storeData{1, []storedTask{}, map[string]any{}}}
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
		if err := atomicfile.Write(damaged, raw); err != nil {
			return nil, err
		}
	}
	if err := atomicfile.Write(path, backup); err != nil {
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
		if t.Completed != nil || t.Repeat == "none" {
			continue
		}
		if t.Dismissed {
			// A series at the end of the supported calendar has no next date.
			if err := t.advance(now); err == nil {
				resumed[i] = t
			}
		} else if sameTime(t.Due, t.Scheduled) {
			// Apply calendar updates to scheduled occurrences, never to snoozes.
			if err := t.alignReminderDate(now.Location()); err == nil && !sameTime(t.Due, t.Scheduled) {
				t.Scheduled = t.Due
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
		if err = atomicfile.Write(s.path+".bak", previous); err != nil {
			return Task{}, err
		}
	}
	if err := atomicfile.Write(s.path, raw); err != nil {
		return Task{}, err
	}
	if !s.saved {
		// The first commit has no previous snapshot. Seed the backup, too.
		_ = atomicfile.Write(s.path+".bak", raw)
	}
	s.data, s.saved = next, true
	return task.copy(), nil
}
