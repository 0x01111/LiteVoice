package main

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPanel(t *testing.T) {
	prev := localTTSURL
	localTTSURL = "http://nas.example/tts"
	defer func() { localTTSURL = prev }()
	old := activeSettings.Load()
	defer activeSettings.Store(old)
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	if e := os.Chdir(t.TempDir()); e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256([]byte("test"))
	h := panelHandler(api{}, hash[:])
	check := func(token, body string, code int) {
		r := httptest.NewRequest("POST", "/settings", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatal(w.Code)
		}
	}
	v := settings{Model: "deepseek-v4-pro", Style: "short", Mode: "nas", Engine: "matcha", Speaker: 0, Speed: 90}
	b, _ := json.Marshal(v)
	check("wrong", string(b), 401)
	check("test", "{}", 400)
	localTTSURL = ""
	check("test", string(b), 400)
	localTTSURL = "http://nas.example/tts"
	check("test", string(b), 200)
	if currentSettings().endpoint() != localTTSURL {
		t.Fatal("lost NAS endpoint")
	}
	activeSettings.Store(nil)
	loadSettings()
	if currentSettings() != v || v.cloud(true) {
		t.Fatal("settings not restored")
	}
	v.Mode = "hybrid"
	if !v.cloud(true) || v.cloud(false) {
		t.Fatal("hybrid")
	}
	v.Mode = "cloud"
	if !v.cloud(false) {
		t.Fatal("cloud")
	}
	v.Speaker = 187
	if v.valid() {
		t.Fatal("invalid speaker")
	}
}
func TestPanelResample(t *testing.T) {
	for _, rate := range []int{16000, 22050, 24000, 44100} {
		b := make([]byte, rate*2)
		for i := 0; i < rate; i++ {
			le.PutUint16(b[2*i:], uint16(i%2*10000))
		}
		pcm := resample(b, rate, 24000)
		if len(pcm) != 48000 {
			t.Fatal(rate)
		}
		for i := 0; i < len(pcm); i += 2 {
			if le.Uint16(pcm[i:]) > 10000 {
				t.Fatal("bad interpolation")
			}
		}
	}
}
func TestNoCloud(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	v := settings{Mode: "nas", Engine: "piper", legacy: bad.URL, Speed: 100, Fallback: true}
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected cloud") }))
	defer cloud.Close()
	a := api{"fake", cloud.URL}
	if _, _, e := a.selectedVoice("", "你好", "", true, v); e == nil {
		t.Fatal("expected error")
	}
}
