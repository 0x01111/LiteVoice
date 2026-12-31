package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func newTestApp(baseURL string) *App {
	cfg := defaultConfig()
	if baseURL != "" {
		cfg.APIBase = baseURL
	}
	a := newApp(context.Background(), cfg)
	a.api.key = "dummy"
	a.api.base = cfg.APIBase
	return a
}

func TestPipeline(t *testing.T) {
	raw := make([]byte, 2048000)
	if _, e := mono(raw); e == nil {
		t.Fatal("silence")
	}
	for i := 10; i < 16000*16; i += 16 {
		le.PutUint16(raw[i:], uint16(i%251))
	}
	p, e := mono(raw)
	if e != nil || len(p) != 44800 {
		t.Fatal(e, len(p))
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dummy" {
			t.Error("auth")
		}
		switch r.URL.Path {
		case asr:
			f, _, e := r.FormFile("file")
			if e != nil {
				t.Error(e)
				return
			}
			defer f.Close()
			b, _ := io.ReadAll(f)
			if len(b) != len(p)+44 || le.Uint32(b[24:]) != 16000 || !bytes.Equal(b[44:], p) {
				t.Error("wav")
			}
			io.WriteString(w, `{"text":"你好"}`)
		case chat:
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "你好") {
				t.Error("question")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"测试成功"}}]}`)
		case tts:
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "测试成功") {
				t.Error("answer")
			}
			w.Header().Set("Content-Type", "audio/pcm")
			w.Write([]byte{1, 2})
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	b, e := newTestApp(server.URL).answer(p)
	if e != nil || len(b) != 2 {
		t.Fatal(e)
	}
}

func TestConversation(t *testing.T) {
	n, plays := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case asr:
			n++
			io.WriteString(w, []string{"", `{"text":"我叫小明"}`, `{"text":"我叫什么"}`, `{"text":"结束对话。"}`}[n])
		case chat:
			b, _ := io.ReadAll(r.Body)
			if n == 2 && (!bytes.Contains(b, []byte("我叫小明")) || !bytes.Contains(b, []byte("你好小明")) || !bytes.Contains(b, []byte("我叫什么"))) {
				t.Error("missing context")
			}
			if n > 2 {
				t.Error("stop sent to chat")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"你好小明"}}]}`)
		case tts:
			w.Header().Set("Content-Type", "audio/pcm")
			w.Write([]byte{1, 2})
		}
	}))
	defer srv.Close()
	a := newTestApp(srv.URL)
	e := a.runConversation(12, func(int) ([]byte, error) { return []byte{1, 2}, nil }, func([]byte) error { plays++; return nil })
	if e != spokenExit || n != 3 || plays != 2 {
		t.Fatal(e, n, plays)
	}
	e = a.runConversation(12, func(int) ([]byte, error) { return mono(make([]byte, 5120)) }, nil)
	if e != finished || n != 3 {
		t.Fatal("silence")
	}
}

func TestWake(t *testing.T) {
	path := t.TempDir() + "/events"
	write := func(text string) {
		if e := os.WriteFile(path, []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(marker)
	w := wakeReader{path: path}
	if e := w.reset(); e != nil {
		t.Fatal(e)
	}
	check := func(want bool) {
		got, e := w.poll()
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	check(false)
	write(marker + marker[:7])
	check(false)
	write(marker + marker)
	check(true)
	check(false)
	write("music")
	check(false)
	os.Rename(path, path+".old")
	write(marker)
	check(true)
	check(false)
	write(marker + marker)
	w.reset()
	check(false)
}
