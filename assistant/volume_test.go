package main

import (
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestMasterRange(t *testing.T) {
	raw := 56
	tb := &toolbox{command: func(_ string, args ...string) (string, error) {
		if args[0] == "get" {
			return fmt.Sprintf("[%d%%]", (raw*100+49)/99), nil
		}
		raw, _ = strconv.Atoi(args[3])
		return "", nil
	}}
	for _, v := range []int{0, 100, 37, -1, 101} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/volume", strings.NewReader(fmt.Sprintf(`{"Volume":%d}`, v)))
		r.Header.Set("Content-Type", "application/json")
		serveVolume(w, r, tb)
		if v < 0 || v > 100 {
			if w.Code != 400 || raw != 37 {
				t.Fatal(v, w.Code, raw)
			}
			continue
		}
		if w.Code != 200 || raw != (v*99+50)/100 {
			t.Fatal(v, w.Code, raw)
		}
	}
	tb.direct(api{}, "把音量调到百分之零")
	if raw != 0 {
		t.Fatal(raw)
	}
	tb.direct(api{}, "音量调到100")
	if raw != 99 {
		t.Fatal(raw)
	}
}
