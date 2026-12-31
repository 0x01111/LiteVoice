package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xiaoya/internal/reminder"
)

func TestReminderReload(t *testing.T) {
	dir := t.TempDir()
	g := reminder.New(dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write([]byte{1, 2})
	}))
	defer srv.Close()
	a := newTestApp(srv.URL)
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, reminder.Zone)
	g.Request(a.synthesize, "十分钟后提醒我喝水", now)
	g.Request(a.synthesize, "每天晚上十点提醒我学习", now)
	g = reminder.New(dir)
	if g.Due(now) || !g.Due(now.Add(10*time.Minute)) {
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
	g.Fire(now.Add(10*time.Minute), play)
	g.Fire(now.Add(time.Hour), play)
	if fired != 2 || g.Due(now.Add(time.Hour)) || !g.Due(now.Add(25*time.Hour)) {
		t.Fatal(fired)
	}
	g.Request(a.synthesize, "取消二号提醒", now)
	if g.Due(now.Add(25 * time.Hour)) {
		t.Fatal("cancel")
	}
}

func TestControls(t *testing.T) {
	writes := 0
	a := newTestApp("")
	tb := a.makeTools()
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
		tb.direct(context.Background(), a.synthesize, q)
	}
	if writes != 0 {
		t.Fatal("unexpected changes")
	}
	if v := tb.direct(context.Background(), a.synthesize, "帮我把音量调到百分之六十二。"); !strings.Contains(v, "62") || writes != 1 {
		t.Fatal(v)
	}
}

func TestToolResponse(t *testing.T) {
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
	a := newTestApp(server.URL)
	a.tools = a.makeTools()
	a.tools.jobs = reminder.New(t.TempDir())
	if _, e := a.answer([]byte{1, 2}); e != nil {
		t.Fatal(e)
	}
}
