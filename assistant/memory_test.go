package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPersistence(t *testing.T) {
	if e := selfTest(); e != nil {
		t.Fatal(e)
	}
	m := &store{path: t.TempDir() + "/memory.json"}
	s := new(session)
	cmd := func(text string) string { r, _ := m.command(s, text); return r }
	cmd("记住我喜欢英文短句。")
	cmd("记住我喜欢英文短句")
	cmd("记住门口有一把伞")
	cmd("记住我的密码是测试")
	info, e := os.Stat(m.path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(e)
	}
	l, e := m.load()
	if e != nil || len(l.Notes) != 2 {
		t.Fatal(l, e)
	}
	cmd("清空所有记忆")
	cmd("取消")
	cmd("确认删除")
	if !strings.Contains(cmd("查看记忆"), "英文短句") {
		t.Fatal("cancel")
	}
	cmd("忘记门口")
	if strings.Contains(cmd("查看记忆"), "一把伞") {
		t.Fatal("delete")
	}
	cmd("关闭自动摘要")
	l, _ = m.load()
	if !l.ManualOnly {
		t.Fatal(l)
	}
}
func TestRecallAndSummary(t *testing.T) {
	m := &store{path: t.TempDir() + "/memory.json"}
	memories = m
	defer func() { memories = nil }()
	m.command(new(session), "记住我喜欢英文短句")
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
	a := api{"dummy", srv.URL}
	s := new(session)
	if _, e := a.respond([]byte{0, 0}, s); e != nil {
		t.Fatal(e)
	}
	m.summarize(a, s)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("no summary")
	}
	m.command(s, "删除所有记忆")
	m.command(s, "确认删除")
	close(release)
	srv.Close()
	time.Sleep(50 * time.Millisecond)
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, e := m.load(); e != nil || len(l.Notes) > 0 {
		t.Fatal("stale write")
	}
}
func TestSummaryRetrieval(t *testing.T) {
	var l library
	for i := 0; i < 100; i++ {
		l.add("摘要", string(rune(0x5000+i))+"口语")
	}
	if len(l.Notes) != 80 || !strings.Contains(l.related("上次聊了什么"), "口语") || l.related("烤面包") != "" {
		t.Fatal("summary selection")
	}
}

func TestNameAcrossSessions(t *testing.T) {
	path := t.TempDir() + "/memory.json"
	m := &store{path: path}
	s := new(session)
	cmd := func(q string) string { r, _ := m.command(s, q); return r }
	if !strings.Contains(cmd("我叫小林。"), "确认记住") {
		t.Fatal("missing confirmation")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("saved too early")
	}
	cmd("确认记住")
	s = new(session)
	m = &store{path: path}
	if !strings.Contains(cmd("我叫什么名字？"), "小林") {
		t.Fatal("lost after restart")
	}
	cmd("记住我叫小安")
	cmd("我叫小王")
	cmd("取消")
	if !strings.Contains(cmd("你还记得我吗？"), "小安") {
		t.Fatal("cancel")
	}
	cmd("忘记小安")
	if !strings.Contains(cmd("我是谁"), "没有保存") {
		t.Fatal("stale identity")
	}
	cmd("记住我叫小明，以后叫我明哥")
	if !strings.Contains(cmd("我叫什么"), "小明") {
		t.Fatal("legacy note")
	}
}
func TestFamilyScope(t *testing.T) {
	var l library
	l.add("家庭", "儿子在上幼儿园")
	l.add("家庭", "妻子")
	if l.related("学英语") != "" || strings.Contains(l.related("我的孩子多大"), "妻子") || !strings.Contains(l.related("我老婆"), "妻子") || !strings.Contains(l.related("我家有几个人"), "幼儿园") {
		t.Fatal("family filter")
	}
}
