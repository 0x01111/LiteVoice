package reminder

import (
	"testing"
	"time"
)

func TestScheduleParsing(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, Zone)
	for _, x := range []struct {
		q, when, label string
		daily          bool
	}{
		{"十分钟后提醒我喝水", "12-31 21:10", "喝水", false},
		{"两小时后提醒我休息", "12-31 23:00", "休息", false},
		{"明天早上七点叫我起床", "01-01 07:00", "该起床了", false},
		{"每天晚上八点提醒我学习英语", "01-01 20:00", "学习英语", true},
		{"每天早上七点半提醒我吃饭", "01-01 07:30", "吃饭", true},
		{"设置一个明天07:05的闹钟", "01-01 07:05", "时间到了", false},
	} {
		v, e := parseAlarm(x.q, now)
		if e != "" || v.When.Format("01-02 15:04") != x.when || v.Label != x.label || v.Daily != x.daily {
			t.Error(v, x, e)
		}
	}
	for _, q := range []string{"今天早上七点提醒我", "十分钟后提醒我喝水用英语怎么说", "明天25点提醒我", "别设置七点的闹钟"} {
		if v, _ := parseAlarm(q, now); !v.When.IsZero() {
			t.Error(q)
		}
	}
}

func TestSamAlarm(t *testing.T) {
	now := time.Date(2026, 12, 26, 23, 9, 0, 0, Zone)
	for _, s := range []string{"11.30提醒我睡觉", "11:30提醒我睡觉", "11．30提醒我睡觉", "11。30提醒我睡觉", "十一点半提醒我睡觉", "今晚十一点三十分提醒我睡觉", "23:30提醒我睡觉", "晚上11点30分提醒我睡觉"} {
		v, msg := parseAlarm(s, now)
		if v.When != time.Date(2026, 12, 26, 23, 30, 0, 0, Zone) || v.Label != "睡觉" || msg != "" || v.Daily {
			t.Fatal(s, v, msg)
		}
	}
	v, _ := parseAlarm("明天上午11.30提醒我睡觉", now)
	if v.When.Hour() != 11 || v.When.Day() != 27 {
		t.Fatal(v)
	}
	v, _ = parseAlarm("11.30提醒我喝水", now)
	if v.When.Hour() != 11 || v.When.Day() != 27 {
		t.Fatal(v)
	}
}
