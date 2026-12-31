package conversation

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRoleSwitchAndPersistence(t *testing.T) {
	day := "2026-12-27"
	path := filepath.Join(t.TempDir(), "role.json")
	m := NewRoles(path, time.Now)
	m.nowDay = func() string { return day }

	s := &Session{Turns: []Message{{"role": "user", "content": "hi"}}}

	// Switch to built-in English teacher via natural phrasing
	reply, switched := m.Command(s, "今天你是个英语老师")
	if !switched || !strings.Contains(reply, "英语老师") {
		t.Fatalf("expected english teacher switch, got reply=%q switched=%v", reply, switched)
	}
	if m.Current().ID != "english" || len(s.Turns) != 0 {
		t.Fatalf("active=%+v turns=%d", m.Current(), len(s.Turns))
	}

	// Reload on the same day keeps the selected role
	m2 := NewRoles(path, time.Now)
	m2.nowDay = func() string { return day }
	if m2.Current().ID != "english" {
		t.Fatalf("expected persisted english role, got %+v", m2.Current())
	}

	// Next calendar day auto-resets to default 小雅
	day = "2026-12-28"
	if m2.Current().ID != "default" {
		t.Fatalf("expected auto-reset next day, got %+v", m2.Current())
	}

	// Built-in switches with trailing phrases and aliases
	for phrase, wantID := range map[string]string{
		"今天你是个英语老师和我对话": "english",
		"切换成故事大王":       "story",
		"变身百科博士":        "expert",
		"换回小雅":          "default",
	} {
		rep, sw := m2.Command(s, phrase)
		if !sw || rep == "" || m2.Current().ID != wantID {
			t.Fatalf("phrase %q -> id=%q want=%q rep=%q sw=%v", phrase, m2.Current().ID, wantID, rep, sw)
		}
	}

	// Dynamic custom role
	rep, sw := m2.Command(s, "今天你是个资深厨师")
	if !sw || m2.Current().ID != "custom" || m2.Current().Name != "资深厨师" || !strings.Contains(rep, "资深厨师") {
		t.Fatalf("custom role failed: active=%+v rep=%q", m2.Current(), rep)
	}

	// Inspect roles
	listRep, _ := m2.Command(s, "有哪些角色")
	if !strings.Contains(listRep, "英语老师") || !strings.Contains(listRep, "故事大王") || !strings.Contains(listRep, "资深厨师") {
		t.Fatalf("unexpected list reply: %q", listRep)
	}
	curRep, _ := m2.Command(s, "你现在是什么角色")
	if !strings.Contains(curRep, "资深厨师") {
		t.Fatalf("unexpected current reply: %q", curRep)
	}
}

func TestRoleNoFalsePositives(t *testing.T) {
	m := NewRoles(filepath.Join(t.TempDir(), "role.json"), time.Now)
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
		rep, sw := m.Command(new(Session), phrase)
		if sw || rep != "" || m.Current().ID != "default" {
			t.Fatalf("false positive on %q: rep=%q sw=%v active=%+v", phrase, rep, sw, m.Current())
		}
	}
}
