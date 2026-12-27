package main

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var historyBase string

const cloudLabel = "DeepSeek · Stella"

type dialog struct {
	ID       string `json:"id"`
	Stamp    string `json:"stamp"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Source   string `json:"source"`
	State    string `json:"state"`
}

func newDialog(q string) *dialog {
	var id [16]byte
	rand.Read(id[:])
	return &dialog{ID: fmt.Sprintf("%x", id), Stamp: deviceNow().Format("2006-01-02 15:04:05"), Question: q}
}
func (d *dialog) mark(source string) {
	if d == nil || source == "" || strings.Contains(d.Source, source) {
		return
	}
	if d.Source != "" {
		d.Source += " + "
	}
	d.Source += source
}

var historyHTTP *http.Client
var historyAuth string
var historyPending = make(chan struct{}, 1)

func setupHistory() bool {
	historyBase = strings.TrimRight(loadTTSURL("history-url"), "/")
	if !strings.HasPrefix(historyBase, "https://") {
		return false
	}
	cert, e := os.ReadFile("nas.pem")
	key, k := os.ReadFile("history-key")
	roots := x509.NewCertPool()
	if e != nil || k != nil || len(key) != 64 || !roots.AppendCertsFromPEM(cert) {
		return false
	}
	historyAuth = string(key)
	historyHTTP = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return true
}
func nasPost(path string, b []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", historyBase+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+historyAuth)
	resp, err := historyHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("NAS rejected request")
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16000))
}
func (d *dialog) save() {
	if historyHTTP == nil {
		return
	}
	b, e := json.Marshal(d)
	if e != nil || len(b) > 64000 {
		return
	}
	dir := "history-outbox"
	path := filepath.Join(dir, d.ID+".json")
	files, _ := filepath.Glob(dir + "/*.json")
	if len(files) >= 200 || os.MkdirAll(dir, 0700) != nil || os.WriteFile(path+".part", b, 0600) != nil || os.Rename(path+".part", path) != nil {
		fmt.Println("history buffer unavailable")
		return
	}
	select {
	case historyPending <- struct{}{}:
	default:
	}
}
func sendHistory() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		files, _ := filepath.Glob("history-outbox/*.json")
		for _, path := range files {
			b, e := os.ReadFile(path)
			if e != nil {
				continue
			}
			if _, e = nasPost("/turn", b); e != nil {
				fmt.Println("history retry pending")
				break
			}
			os.Remove(path)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-historyPending:
		}
	}
}
