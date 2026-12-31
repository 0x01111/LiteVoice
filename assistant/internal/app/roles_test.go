package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"xiaoya/internal/conversation"
)

func TestRoleInlineSwitchInjectsPromptToLLM(t *testing.T) {
	var gotSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case asr:
			io.WriteString(w, `{"text":"今天你是个英语老师，教我怎么用英语点咖啡"}`)
		case chat:
			var req struct {
				Messages []map[string]string `json:"messages"`
			}
			b, _ := io.ReadAll(r.Body)
			json.Unmarshal(b, &req)
			if len(req.Messages) > 0 {
				gotSystem = req.Messages[0]["content"]
			}
			io.WriteString(w, `{"choices":[{"message":{"content":"Sure! You can say: May I have a latte, please?"}}]}`)
		case tts:
			w.Header().Set("Content-Type", "audio/pcm")
			w.Write(bytes.Repeat([]byte{1, 2}, 2400))
		}
	}))
	defer srv.Close()

	a := newTestApp(srv.URL)
	a.roles = conversation.NewRoles(filepath.Join(t.TempDir(), "role.json"), deviceNow)
	if _, e := a.respond([]byte{1, 2}, new(conversation.Session)); e != nil {
		t.Fatal(e)
	}
	if a.roles.Current().ID != "english" {
		t.Fatalf("expected active role english, got %+v", a.roles.Current())
	}
	if !strings.Contains(gotSystem, "英语口语老师") {
		t.Fatalf("expected english teacher system prompt sent to LLM, got: %q", gotSystem)
	}
}
