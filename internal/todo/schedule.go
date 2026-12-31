package todo

import (
	"errors"
	"time"

	"shiji/internal/workcalendar"
)

func sameTime(a, b *int64) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func sameSchedule(a, b Task) bool {
	return sameTime(a.Due, b.Due) && a.Repeat == b.Repeat && a.SkipHolidays == b.SkipHolidays &&
		(a.Repeat != "interval" || a.IntervalMinutes == b.IntervalMinutes)
}

func (t Task) skipsDate(date time.Time) bool {
	if t.Repeat == "weekdays" {
		return !workcalendar.IsWorkday(date)
	}
	return t.SkipHolidays && workcalendar.IsHoliday(date)
}

func (t Task) dayStep() int {
	if t.Repeat == "weekly" {
		return 7
	}
	return 1
}

// Adjust the first occurrence without changing the weekday of a weekly series.
func (t *Task) alignReminderDate(loc *time.Location) error {
	if t.Repeat != "weekdays" && !t.SkipHolidays {
		return nil
	}
	due := time.UnixMilli(*t.Due).In(loc)
	for t.skipsDate(due) {
		due = due.AddDate(0, 0, t.dayStep())
	}
	ms := due.UnixMilli()
	if !validMillis(ms) {
		return errors.New("下次重复时间超出范围")
	}
	t.Due = &ms
	return nil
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
		step := t.dayStep()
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
			if t.skipsDate(candidate) {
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
		t.Repeat, t.Spawned, t.SkipHolidays = "none", false, false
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
