package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xiaoya/internal/conversation"
)

func TestRecallAndSummary(t *testing.T) {
	m := conversation.NewStore(t.TempDir() + "/memory.json")
	m.Command(new(conversation.Session), "记住我喜欢英文短句")
	done := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case asr:
			io.WriteString(w, `{"text":"我喜欢什么"}`)
		case chat:
			b, _ := io.ReadAll(r.Body)
			if strings.Contains(string(b), "只总结") {
				close(done)
				<-release
			} else if !strings.Contains(string(b), "英文短句") {
				t.Error("missing recall")
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"英语练习"}}]}`)
		case tts:
			w.Header().Set("Content-Type", "audio/pcm")
			w.Write([]byte{1, 2})
		}
	}))
	defer srv.Close()
	a := newTestApp(srv.URL)
	a.memories = m
	s := new(conversation.Session)
	if _, e := a.respond([]byte{0, 0}, s); e != nil {
		t.Fatal(e)
	}
	m.Summarize(a.summarize, s)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("no summary")
	}
	m.Command(s, "删除所有记忆")
	m.Command(s, "确认删除")
	close(release)
	srv.Close()
	time.Sleep(50 * time.Millisecond)

	if l, e := m.Inspect(); e != nil || len(l.Notes) > 0 {
		t.Fatal("stale write")
	}
}
