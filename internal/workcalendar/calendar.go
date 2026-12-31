// Package workcalendar applies mainland China's published holiday and make-up days
// to the local calendar date used by the reminder.
package workcalendar

import (
	_ "embed"
	"encoding/json"
	"slices"
	"time"
)

// Sources: https://www.gov.cn/zhengce/content/202511/content_7047090.htm
// and https://www.gov.cn/zhengce/content/202611/content_7085101.htm
//
//go:embed calendar.json
var dates string

var calendar struct {
	Holidays []string
	Workdays []string
}

func init() {
	if err := json.Unmarshal([]byte(dates), &calendar); err != nil {
		panic(err)
	}
}

// JSON supplies the same exceptions to the offline preview in WebKit.
func JSON() string { return dates }

func IsHoliday(t time.Time) bool {
	return slices.Contains(calendar.Holidays, t.Format(time.DateOnly))
}

func IsWorkday(t time.Time) bool {
	if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		return slices.Contains(calendar.Workdays, t.Format(time.DateOnly))
	}
	return !IsHoliday(t)
}
