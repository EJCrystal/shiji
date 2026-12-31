package todo

import (
	"errors"
	"fmt"
	"strings"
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
	SkipHolidays    bool   `json:"skipHolidays,omitempty"`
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
	if t.Repeat != "daily" && t.Repeat != "weekly" {
		t.SkipHolidays = false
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
