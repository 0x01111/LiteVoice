package panel

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"xiaoya/internal/audio"
	"xiaoya/internal/speech"
)

//go:embed panel.html
var panelHTML []byte

func (p *Store) handler(client speech.Client, volume func(int, int) (int, string), hash []byte) http.Handler {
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
			ServeVolume(w, r, volume)
			return
		}
		if r.URL.Path == "/settings" && r.Method == "GET" {
			json.NewEncoder(w).Encode(p.Current())
			return
		}
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(400)
			return
		}
		var v Settings
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		dec.DisallowUnknownFields()
		if dec.Decode(&v) != nil || !v.Valid() {
			w.WriteHeader(400)
			return
		}
		if v.Mode != "cloud" && v.Endpoint(p.LocalURL) == "" {
			http.Error(w, "NAS TTS URL required", http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/settings":
			if p.saveSettings("settings.json", v) != nil {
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
				pcm, e = client.Cloud(r.Context(), text)
			} else {
				pcm, _, e = speech.Local(r.Context(), v.Endpoint(p.LocalURL), "", text)
			}
			if e != nil {
				w.WriteHeader(502)
				return
			}
			b := audio.Wave(v.Adjust(pcm), 24000)
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(b)
		default:
			w.WriteHeader(404)
		}
	})
}

func (p *Store) Start(ctx context.Context, client speech.Client, volume func(int, int) (int, string)) {
	b, e := os.ReadFile("panel.sha")
	if e != nil {
		return
	}
	hash, e := hex.DecodeString(strings.TrimSpace(string(b)))
	if e != nil || len(hash) != 32 {
		return
	}
	srv := &http.Server{Handler: p.handler(client, volume, hash), ReadTimeout: 5 * time.Second, WriteTimeout: 75 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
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

func ServeVolume(w http.ResponseWriter, r *http.Request, volume func(int, int) (int, string)) {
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
	n, msg := volume(0, target)
	if msg != "" {
		w.WriteHeader(503)
		return
	}
	json.NewEncoder(w).Encode(map[string]int{"Volume": n})
}
