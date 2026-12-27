package main

import (
	"strings"
	"testing"
)

func TestLabels(t *testing.T) {
	d := newDialog("测试")
	d.mark("NAS · Matcha")
	d.mark(cloudLabel)
	d.mark("NAS · Matcha")
	if strings.Count(d.Source, "NAS") != 1 || !strings.Contains(d.Source, "DeepSeek") {
		t.Fatal(d.Source)
	}
}
func TestSpeakerSession(t *testing.T) {
	a, b := make([]float64, 192), make([]float64, 192)
	a[0] = 1
	b[1] = 1
	if !sameSpeaker(a, a) || sameSpeaker(a, b) || sameSpeaker(a, nil) || speakerAction("锁定我的声音。") != 1 || speakerAction("怎么锁定我的声音？") != 0 {
		t.Fatal("speaker gate")
	}
}
