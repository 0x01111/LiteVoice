package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoleSwitchAndPersistence(t *testing.T) {
	day := "2026-12-27"
	path := filepath.Join(t.TempDir(), "role.json")
	m := makeRoles(path)
	m.nowDay = func() string { return day }

	s := &session{turns: history{{"role": "user", "content": "hi"}}}

	// Switch to built-in English teacher via natural phrasing
	reply, switched := m.command(s, "今天你是个英语老师")
	if !switched || !strings.Contains(reply, "英语老师") {
		t.Fatalf("expected english teacher switch, got reply=%q switched=%v", reply, switched)
	}
	if m.current().ID != "english" || len(s.turns) != 0 {
		t.Fatalf("active=%+v turns=%d", m.current(), len(s.turns))
	}

	// Reload on the same day keeps the selected role
	m2 := makeRoles(path)
	m2.nowDay = func() string { return day }
	if m2.current().ID != "english" {
		t.Fatalf("expected persisted english role, got %+v", m2.current())
	}

	// Next calendar day auto-resets to default 小雅
	day = "2026-12-28"
	if m2.current().ID != "default" {
		t.Fatalf("expected auto-reset next day, got %+v", m2.current())
	}

	// Built-in switches with trailing phrases and aliases
	for phrase, wantID := range map[string]string{
		"今天你是个英语老师和我对话": "english",
		"切换成故事大王":       "story",
		"变身百科博士":        "expert",
		"换回小雅":          "default",
	} {
		rep, sw := m2.command(s, phrase)
		if !sw || rep == "" || m2.current().ID != wantID {
			t.Fatalf("phrase %q -> id=%q want=%q rep=%q sw=%v", phrase, m2.current().ID, wantID, rep, sw)
		}
	}

	// Dynamic custom role
	rep, sw := m2.command(s, "今天你是个资深厨师")
	if !sw || m2.current().ID != "custom" || m2.current().Name != "资深厨师" || !strings.Contains(rep, "资深厨师") {
		t.Fatalf("custom role failed: active=%+v rep=%q", m2.current(), rep)
	}

	// Inspect roles
	listRep, _ := m2.command(s, "有哪些角色")
	if !strings.Contains(listRep, "英语老师") || !strings.Contains(listRep, "故事大王") || !strings.Contains(listRep, "资深厨师") {
		t.Fatalf("unexpected list reply: %q", listRep)
	}
	curRep, _ := m2.command(s, "你现在是什么角色")
	if !strings.Contains(curRep, "资深厨师") {
		t.Fatalf("unexpected current reply: %q", curRep)
	}
}

func TestRoleNoFalsePositives(t *testing.T) {
	m := makeRoles(filepath.Join(t.TempDir(), "role.json"))
	for _, phrase := range []string{
		"今天是个好日子",
		"今天是星期几",
		"今天天气怎么样",
		"你是英语老师吗？",
		"英语老师用英文怎么说？",
		"你是个天才",
		"你是谁？",
		"把音量调到百分之三十",
		"用英语怎么说苹果",
	} {
		rep, sw := m.command(new(session), phrase)
		if sw || rep != "" || m.current().ID != "default" {
			t.Fatalf("false positive on %q: rep=%q sw=%v active=%+v", phrase, rep, sw, m.current())
		}
	}
}

func TestRoleInlineSwitchInjectsPromptToLLM(t *testing.T) {
	prevRoles := roles
	prevLocal := localTTSURL
	localTTSURL = ""
	roles = makeRoles(filepath.Join(t.TempDir(), "role.json"))
	defer func() {
		roles = prevRoles
		localTTSURL = prevLocal
	}()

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

	a := api{"dummy", srv.URL}
	if _, e := a.respond([]byte{1, 2}, new(session)); e != nil {
		t.Fatal(e)
	}
	if roles.current().ID != "english" {
		t.Fatalf("expected active role english, got %+v", roles.current())
	}
	if !strings.Contains(gotSystem, "英语口语老师") {
		t.Fatalf("expected english teacher system prompt sent to LLM, got: %q", gotSystem)
	}
}
