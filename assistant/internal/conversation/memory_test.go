package conversation

import (
	"os"
	"strings"
	"testing"
)

func TestPersistence(t *testing.T) {
	if e := SelfTest(); e != nil {
		t.Fatal(e)
	}
	m := &Store{path: t.TempDir() + "/memory.json"}
	s := new(Session)
	cmd := func(text string) string { r, _ := m.Command(s, text); return r }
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
	m := &Store{path: path}
	s := new(Session)
	cmd := func(q string) string { r, _ := m.Command(s, q); return r }
	if !strings.Contains(cmd("我叫小林。"), "确认记住") {
		t.Fatal("missing confirmation")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("saved too early")
	}
	cmd("确认记住")
	s = new(Session)
	m = &Store{path: path}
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
