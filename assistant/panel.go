package main

import (
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"

	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed panel.html
var panelHTML []byte

type settings struct {
	Model    string
	Style    string
	Mode     string
	Engine   string
	Speaker  int
	Fallback bool
	Speed    int
	Boost    int
	legacy   string
}

var activeSettings atomic.Pointer[settings]
var styles = map[string]string{"normal": "", "short": " 回答尽量简明，直接说重点。", "kind": " 用温柔、亲切的语气和自然的短句回答。", "fun": " 语气活泼，适当加入有趣的比喻，方便听懂。"}
var names = map[string]string{"piper": "Piper", "matcha": "Matcha"}

func currentSettings() settings {
	if s := activeSettings.Load(); s != nil {
		return *s
	}
	v := settings{Model: "deepseek-flash", Style: "normal", Mode: "hybrid", Engine: "matcha", Fallback: true, Speed: 100, legacy: localTTSURL}
	if localTTSURL == "" {
		v.Mode = "cloud"
	}
	return v
}
func (s settings) valid() bool {
	_, ok := styles[s.Style]
	if !ok || (s.Model != "deepseek-flash" && s.Model != "deepseek-v4-pro") || (s.Mode != "cloud" && s.Mode != "hybrid" && s.Mode != "nas") || s.Engine != "matcha" || s.Speed < 90 || s.Speed > 110 {
		return false
	}
	return s.Speaker == 0 && s.Boost >= -1 && s.Boost <= 1
}
func (s settings) endpoint() string {
	if s.legacy != "" {
		return s.legacy
	}
	return localTTSURL
}
func (s settings) cloud(special bool) bool { return s.Mode == "cloud" || s.Mode == "hybrid" && special }
func (s settings) adjust(p []byte) []byte {
	p = s.enhance(p)
	if s.Speed == 100 || len(p) < 4 {
		return p
	}
	return resample(p, s.Speed, 100)
}

var settingsMu sync.Mutex

func saveSettings(path string, v settings) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if !v.valid() {
		return errors.New("invalid settings")
	}
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".part", data, 0600); e != nil {
		return e
	}
	if e = os.Rename(path+".part", path); e != nil {
		return e
	}
	activeSettings.Store(&v)
	return nil
}
func loadSettings() {
	var v settings
	if b, e := os.ReadFile("settings.json"); e == nil && json.Unmarshal(b, &v) == nil && v.valid() {
		activeSettings.Store(&v)
	}
}
func panelHandler(a api, hash []byte) http.Handler {
	busy := make(chan struct{}, 1)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(panelHTML)
			return
		}
		token := r.Header.Get("Authorization")
		sum := sha256.Sum256([]byte(strings.TrimPrefix(token, "Bearer ")))
		if !strings.HasPrefix(token, "Bearer ") || subtle.ConstantTimeCompare(hash, sum[:]) != 1 {
			time.Sleep(400 * time.Millisecond)
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/volume" {
			serveVolume(w, r, &toolbox{command: execute})
			return
		}
		if r.URL.Path == "/settings" && r.Method == "GET" {
			json.NewEncoder(w).Encode(currentSettings())
			return
		}
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(400)
			return
		}
		var v settings
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&v) != nil || !v.valid() {
			w.WriteHeader(400)
			return
		}
		if v.Mode != "cloud" && v.endpoint() == "" {
			http.Error(w, "NAS TTS URL required", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/settings":
			if saveSettings("settings.json", v) != nil {
				w.WriteHeader(500)
				return
			}
			json.NewEncoder(w).Encode(v)
		case "/preview":
			select {
			case busy <- struct{}{}:
				defer func() { <-busy }()
			default:
				w.WriteHeader(429)
				return
			}
			// Preview must never silently bill a cloud fallback.
			var pcm []byte
			var e error
			text := "早上好，Good morning! 咱们去公园吧。"
			if v.Mode == "cloud" {
				pcm, e = a.cloudSpeech(text)
			} else {
				pcm, _, e = localSpeech(v.endpoint(), "", text)
			}
			if e != nil {
				w.WriteHeader(502)
				return
			}
			b := wave(v.adjust(pcm))
			le.PutUint32(b[24:], 24000)
			le.PutUint32(b[28:], 48000)
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(b)
		default:
			w.WriteHeader(404)
		}
	})
}
func startPanel(a api) {
	b, e := os.ReadFile("panel.sha")
	if e != nil {
		return
	}
	hash, e := hex.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(hash) != 32 {
		return
	}
	srv := &http.Server{Handler: panelHandler(a, hash), ReadTimeout: 5 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
	go func() {
		for ctx.Err() == nil {
			iface, e := net.InterfaceByName("wlan0")
			if e == nil {
				addrs, _ := iface.Addrs()
				for _, addr := range addrs {
					ip, _, _ := net.ParseCIDR(addr.String())
					if ip.To4() == nil || !ip.IsPrivate() {
						continue
					}
					srv.Addr = net.JoinHostPort(ip.String(), "8080")
					fmt.Println("settings", srv.Addr)
					if e = srv.ListenAndServe(); e != nil {
						fmt.Println("settings stopped", e)
					}
				}
			}
			time.Sleep(10 * time.Second)
		}
	}()
}

func serveVolume(w http.ResponseWriter, r *http.Request, t *toolbox) {
	target := -1
	if r.Method == "POST" && r.Header.Get("Content-Type") == "application/json" {
		var v struct{ Volume *int }
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
		if err != nil || json.Unmarshal(raw, &v) != nil || v.Volume == nil || *v.Volume < 0 || *v.Volume > 100 {
			w.WriteHeader(400)
			return
		}
		target = *v.Volume
	} else if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	n, msg := t.masterLevel(0, target)
	if msg != "" {
		w.WriteHeader(503)
		return
	}
	json.NewEncoder(w).Encode(map[string]int{"Volume": n})
}
