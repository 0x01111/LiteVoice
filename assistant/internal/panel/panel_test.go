package panel

import (
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"xiaoya/internal/speech"
)

func TestPanel(t *testing.T) {
	p := new(Store)
	prev := p.LocalURL
	p.LocalURL = "http://nas.example/tts"
	defer func() { p.LocalURL = prev }()
	old := p.active.Load()
	defer p.active.Store(old)
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	if e := os.Chdir(t.TempDir()); e != nil {
		t.Fatal(e)
	}
	hash := sha256.Sum256([]byte("test"))
	h := p.handler(speech.Client{}, nil, hash[:])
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
	v := Settings{Model: "deepseek-v4-pro", Style: "short", Mode: "nas", Engine: "matcha", Speaker: 0, Speed: 90}
	b, _ := json.Marshal(v)
	check("wrong", string(b), 401)
	check("test", "{}", 400)
	p.LocalURL = ""
	check("test", string(b), 400)
	p.LocalURL = "http://nas.example/tts"
	check("test", string(b), 200)
	if p.Current().Endpoint(p.LocalURL) != p.LocalURL {
		t.Fatal("lost NAS endpoint")
	}
	p.active.Store(nil)
	p.Load()
	if p.Current() != v || v.Cloud(true) {
		t.Fatal("settings not restored")
	}
	v.Mode = "hybrid"
	if !v.Cloud(true) || v.Cloud(false) {
		t.Fatal("hybrid")
	}
	v.Mode = "cloud"
	if !v.Cloud(false) {
		t.Fatal("cloud")
	}
	v.Speaker = 187
	if v.Valid() {
		t.Fatal("invalid speaker")
	}
}
