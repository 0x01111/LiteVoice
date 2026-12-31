package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"xiaoya/internal/llm"
)

const (
	host = "https://api.deepseek.com"
	asr  = "/v1/tools/asr"
	chat = "/chat/completions"
	tts  = "/v1/tools/tts"
)

var (
	le       = binary.LittleEndian
	finished = errors.New("session ended")
)

type api struct {
	key  string
	base string
	http *http.Client
}

func (a api) httpClient() *http.Client {
	if a.http != nil {
		return a.http
	}
	return &http.Client{
		Timeout:       35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (a api) post(requestCtx context.Context, path, typ string, body []byte) ([]byte, error) {
	fmt.Println(path)
	r, e := http.NewRequestWithContext(requestCtx, "POST", a.base+path, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	r.Header.Set("Authorization", "Bearer "+a.key)
	r.Header.Set("Content-Type", typ)
	resp, e := a.httpClient().Do(r)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("%s HTTP %d", path, resp.StatusCode)
	}
	if path == tts && !strings.HasPrefix(resp.Header.Get("Content-Type"), "audio/") && !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/octet-stream") {
		return nil, errors.New("unexpected TTS content")
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4800001))
	if e != nil {
		return nil, fmt.Errorf("%s read error (%d bytes): %w", path, len(b), e)
	}
	if len(b) == 0 || len(b) > 4800000 {
		return nil, fmt.Errorf("%s invalid response length %d", path, len(b))
	}
	return b, nil
}

func (a *App) chatClient() llm.Client {
	return llm.Client{Base: a.api.base, Key: a.api.key}
}

func (a *App) summarize(body []byte) ([]byte, error) {
	return a.api.post(a.ctx, chat, "application/json", body)
}
