package nas

import (
	"bytes"
	"context"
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

type Dialog struct {
	ID       string `json:"id"`
	Stamp    string `json:"stamp"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Source   string `json:"source"`
	State    string `json:"state"`
}

func NewDialog(q string, now time.Time) *Dialog {
	var id [16]byte
	rand.Read(id[:])
	return &Dialog{ID: fmt.Sprintf("%x", id), Stamp: now.Format("2006-01-02 15:04:05"), Question: q}
}

func (d *Dialog) Mark(source string) {
	if d == nil || source == "" || strings.Contains(d.Source, source) {
		return
	}
	if d.Source != "" {
		d.Source += " + "
	}
	d.Source += source
}

// Client owns the HTTPS transport and local outbox for NAS history sync and voice embeddings.
type Client struct {
	baseURL    string
	auth       string
	outboxDir  string
	httpClient *http.Client
	pending    chan struct{}
}

// Open builds a Client from an HTTPS base URL, PEM certificate, and 64-byte token file.
// It returns nil if any configuration is missing or invalid.
func Open(baseURL, certPath, keyPath, outboxDir string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if !strings.HasPrefix(base, "https://") {
		return nil
	}
	cert, e := os.ReadFile(certPath)
	key, k := os.ReadFile(keyPath)
	roots := x509.NewCertPool()
	if e != nil || k != nil || len(key) != 64 || !roots.AppendCertsFromPEM(cert) {
		return nil
	}
	hc := &http.Client{
		Timeout:       4 * time.Second,
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return NewClient(base, string(key), outboxDir, hc)
}

// NewClient constructs a Client with an explicit HTTP client (useful for tests or custom endpoints).
func NewClient(baseURL, auth, outboxDir string, httpClient *http.Client) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil
	}
	if strings.TrimSpace(outboxDir) == "" {
		outboxDir = "history-outbox"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 4 * time.Second}
	}
	return &Client{
		baseURL:    base,
		auth:       auth,
		outboxDir:  outboxDir,
		httpClient: httpClient,
		pending:    make(chan struct{}, 1),
	}
}

func (c *Client) post(ctx context.Context, path string, b []byte) ([]byte, error) {
	if c == nil || c.httpClient == nil {
		return nil, errNoHistory
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.auth)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("NAS rejected request")
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16000))
}

func (c *Client) Save(d *Dialog) {
	if c == nil || d == nil || c.httpClient == nil {
		return
	}
	b, e := json.Marshal(d)
	if e != nil || len(b) > 64000 {
		return
	}
	dir := c.outboxDir
	path := filepath.Join(dir, d.ID+".json")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) >= 200 || os.MkdirAll(dir, 0700) != nil || os.WriteFile(path+".part", b, 0600) != nil || os.Rename(path+".part", path) != nil {
		fmt.Println("history buffer unavailable")
		return
	}
	select {
	case c.pending <- struct{}{}:
	default:
	}
}

func (c *Client) flush(ctx context.Context) {
	files, _ := filepath.Glob(filepath.Join(c.outboxDir, "*.json"))
	for _, path := range files {
		b, e := os.ReadFile(path)
		if e != nil {
			continue
		}
		if _, e = c.post(ctx, "/turn", b); e != nil {
			fmt.Println("history retry pending")
			break
		}
		os.Remove(path)
	}
}

func (c *Client) Send(ctx context.Context) {
	if c == nil {
		return
	}
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		c.flush(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-c.pending:
		}
	}
}
