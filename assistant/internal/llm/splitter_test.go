package llm

import (
	"strings"
	"testing"
)

func TestSentenceSplitterFirstChunkFastAndDecimalsSafe(t *testing.T) {
	var sp Splitter
	var got []string
	for _, d := range []string{
		"圆周率约等于3.14，",
		"今天天气不错，我们出去走走吧。",
		"第二句再补一点详细说明，",
		"确保不会切得太碎。",
		"最后一句收尾",
	} {
		got = append(got, sp.Push(d)...)
	}
	got = append(got, sp.Flush()...)

	if len(got) < 3 {
		t.Fatalf("expected >=3 chunks, got %#v", got)
	}
	if !strings.Contains(got[0], "3.14") {
		t.Fatalf("decimal 3.14 should stay intact in first chunk: %#v", got)
	}
	joined := strings.Join(got, "")
	if !strings.Contains(joined, "最后一句收尾") {
		t.Fatalf("missing trailing flush: %#v", got)
	}
}
