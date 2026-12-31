package todo

import (
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
	"time"
)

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
			if err := t.alignReminderDate(now.Location()); err != nil {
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
				t.SkipHolidays = old.SkipHolidays
			} else if !sameSchedule(old.Task, *original) || !sameTime(old.Completed, original.Completed) ||
				old.Dismissed != original.Dismissed {
				return Task{}, errors.New("编辑期间提醒或完成状态已变化，请重新打开待办后再修改提醒")
			}
		}
		if !sameSchedule(t, old.Task) {
			if old.Completed != nil {
				return Task{}, errors.New("请先恢复已完成的待办，再修改提醒")
			}
			if err := t.alignReminderDate(s.now().Location()); err != nil {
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
