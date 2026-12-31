package nas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xiaoya/internal/speech"
)

func TestLabels(t *testing.T) {
	d := NewDialog("测试", time.Now())
	d.Mark("NAS · Matcha")
	d.Mark(speech.CloudLabel)
	d.Mark("NAS · Matcha")
	if strings.Count(d.Source, "NAS") != 1 || !strings.Contains(d.Source, "DeepSeek") {
		t.Fatal(d.Source)
	}
}

func TestSpeakerSession(t *testing.T) {
	a, b := make([]float64, 192), make([]float64, 192)
	a[0] = 1
	b[1] = 1
	if !SameSpeaker(a, a) || SameSpeaker(a, b) || SameSpeaker(a, nil) || SpeakerAction("锁定我的声音。") != 1 || SpeakerAction("怎么锁定我的声音？") != 0 {
		t.Fatal("speaker gate")
	}
}

func TestOutboxRetainsOnFailureAndDeletesOnSuccess(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	var seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/turn" || fail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	outbox := filepath.Join(t.TempDir(), "history-outbox")
	c := NewClient(srv.URL, "secret-token", outbox, srv.Client())
	d := NewDialog("你好", time.Now())
	d.Answer = "你好！"
	c.Save(d)

	c.flush(context.Background())
	files, _ := filepath.Glob(filepath.Join(outbox, "*.json"))
	if len(files) != 1 || seenAuth != "Bearer secret-token" {
		t.Fatalf("expected 1 retained outbox file, got %d (auth=%q)", len(files), seenAuth)
	}

	fail.Store(false)
	c.flush(context.Background())
	files, _ = filepath.Glob(filepath.Join(outbox, "*.json"))
	if len(files) != 0 {
		t.Fatalf("expected empty outbox after success, got %d", len(files))
	}
}
