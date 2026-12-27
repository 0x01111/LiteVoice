package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestScheduleParsing(t *testing.T) {
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, zone)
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
func TestReminderReload(t *testing.T) {
	dir := t.TempDir()
	g := &agenda{dir: dir}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write([]byte{1, 2})
	}))
	defer srv.Close()
	a := api{"dummy", srv.URL}
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, zone)
	g.request(a, "十分钟后提醒我喝水", now)
	g.request(a, "每天晚上十点提醒我学习", now)
	g = &agenda{dir: dir}
	if g.due(now) || !g.due(now.Add(10*time.Minute)) {
		t.Fatal("due")
	}
	fired := 0
	play := func(b []byte) error {
		if len(b) != 2 {
			t.Fatal("audio")
		}
		fired++
		return nil
	}
	g.fire(now.Add(10*time.Minute), play)
	g.fire(now.Add(time.Hour), play)
	if fired != 2 || g.due(now.Add(time.Hour)) || !g.due(now.Add(25*time.Hour)) {
		t.Fatal(fired)
	}
	g.request(a, "取消二号提醒", now)
	if g.due(now.Add(25 * time.Hour)) {
		t.Fatal("cancel")
	}
}
func TestControls(t *testing.T) {
	writes := 0
	tb := makeTools()
	tb.command = func(bin string, args ...string) (string, error) {
		switch bin {
		case "amixer":
			if args[0] == "get" {
				return fmt.Sprintf("Volume [%d%%]", 57+writes*5), nil
			}
		case "hciconfig":
			return "UP RUNNING", nil
		case "hcitool":
			return "ACL", nil
		}
		writes++
		return "", nil
	}
	for _, q := range []string{"打开蓝牙用英语怎么说", "不要调大音量", "关闭蓝牙", "把音量调到百分之一百二十", "查一下音量", "把音量调到30;exit"} {
		tb.direct(api{}, q)
	}
	if writes != 0 {
		t.Fatal("unexpected changes")
	}
	if v := tb.direct(api{}, "帮我把音量调到百分之六十二。"); !strings.Contains(v, "62") || writes != 1 {
		t.Fatal(v)
	}
}
func TestToolResponse(t *testing.T) {
	deviceTools = makeTools()
	defer func() { deviceTools = nil }()
	deviceTools.jobs.dir = t.TempDir()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case asr:
			io.WriteString(w, `{"text":"有啥定时计划"}`)
		case chat:
			if !strings.Contains(string(b), "speaker_status") {
				t.Error("schemas")
			}
			io.WriteString(w, `{"choices":[{"message":{"tool_calls":[{"function":{"name":"list_reminders","arguments":"{}"}}]}}]}`)
		case tts:
			if !strings.Contains(string(b), "没有提醒") {
				t.Error("tool output")
			}
			w.Header().Set("Content-Type", "audio/pcm")
			w.Write([]byte{1, 2})
		}
	}))
	defer server.Close()
	if _, e := (api{"dummy", server.URL}).answer([]byte{1, 2}); e != nil {
		t.Fatal(e)
	}
}

func TestSamAlarm(t *testing.T) {
	now := time.Date(2026, 12, 26, 23, 9, 0, 0, zone)
	for _, s := range []string{"11.30提醒我睡觉", "11:30提醒我睡觉", "11．30提醒我睡觉", "11。30提醒我睡觉", "十一点半提醒我睡觉", "今晚十一点三十分提醒我睡觉", "23:30提醒我睡觉", "晚上11点30分提醒我睡觉"} {
		v, msg := parseAlarm(s, now)
		if v.When != time.Date(2026, 12, 26, 23, 30, 0, 0, zone) || v.Label != "睡觉" || msg != "" || v.Daily {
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
