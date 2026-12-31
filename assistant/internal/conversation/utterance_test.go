package conversation

import "testing"

func TestNumber(t *testing.T) {
	for raw, want := range map[string]int{"两": 2, "二十": 20, "六十二": 62, "一百": 100, "0": 0, "07": 7, "〇八": 8, "": -1, "四点": -1} {
		if got := Number(raw); got != want {
			t.Errorf("Number(%q)=%d, want %d", raw, got, want)
		}
	}
}

func TestSensitive(t *testing.T) {
	for raw, want := range map[string]bool{"我的验证码": true, "API_KEY": true, "1234567": true, "请提醒我喝水": false} {
		if got := Sensitive(raw); got != want {
			t.Errorf("Sensitive(%q)=%t, want %t", raw, got, want)
		}
	}
}
