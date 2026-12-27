package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

var speechDir string
var localTTSURL string

var piperFailure struct {
	sync.Mutex
	endpoint string
	until    time.Time
}

func piperReady(endpoint string) bool {
	piperFailure.Lock()
	defer piperFailure.Unlock()
	return endpoint != piperFailure.endpoint || time.Now().After(piperFailure.until)
}

func preferStella(role, question string, previous bool) bool {
	if role == "english" || role == "story" {
		return true
	}
	q := strings.ToLower(strings.TrimSpace(question))
	for _, word := range []string{"英语", "英文", "口语", "发音", "跟读", "怎么读", "怎么说", "翻译成英", "故事", "童话", "绘本", "english", "tell me a story"} {
		if strings.Contains(q, word) {
			return true
		}
	}
	if previous {
		for _, word := range []string{"继续", "然后呢", "再来", "再讲", "再说", "后来呢", "下一", "慢一点", "再读", "接着", "再换", "还有呢", "go on", "again"} {
			if strings.HasPrefix(q, word) {
				return true
			}
		}
	}
	latin := 0
	for _, r := range q {
		if unicode.Is(unicode.Han, r) {
			return false
		}
		if r >= 'a' && r <= 'z' {
			latin++
		}
	}
	return latin >= 2 || previous && latin > 0
}

var localTTSClient = &http.Client{
	Timeout: 25 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func loadTTSURL(path string) string {
	b, e := os.ReadFile(path)
	if e != nil {
		return ""
	}
	raw := strings.TrimSpace(string(b))
	if raw == "" {
		return ""
	}
	u, e := url.Parse(raw)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return raw
}

func localSpeech(endpoint, question, text string, labels ...*string) ([]byte, string, error) {
	payload := map[string]any{
		"text":        text,
		"voice":       "auto",
		"format":      "pcm",
		"sample_rate": 24000,
	}
	engine := localEngine(endpoint)
	matcha := engine != "piper"
	if matcha {
		u, _ := url.Parse(endpoint)
		query := u.Query()
		sid, _ := strconv.Atoi(query.Get("sid"))
		query.Del("sid")
		query.Del("model")
		u.RawQuery = query.Encode()
		endpoint = u.String()
		payload = map[string]any{"model": engine, "text": text, "sid": sid}
	} else if q := strings.TrimSpace(question); q != "" {
		payload["question"] = q
	}
	body, e := json.Marshal(payload)
	if e != nil {
		return nil, "", e
	}
	budget := time.Duration(min(22, 6+units(text)/10)) * time.Second
	callCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	r, e := http.NewRequestWithContext(callCtx, "POST", endpoint, bytes.NewReader(body))
	if e != nil {
		return nil, "", e
	}
	r.Header.Set("Content-Type", "application/json")
	resp, e := localTTSClient.Do(r)
	if e != nil {
		return nil, "", e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("local TTS HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "audio/") && !strings.HasPrefix(ct, "application/octet-stream") {
		return nil, "", errors.New("unexpected local TTS content")
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 4800001))
	if e != nil || len(b) < 4800 || len(b) > 4800000 || len(b)%2 != 0 {
		return nil, "", errors.New("invalid local TTS PCM")
	}
	if matcha {
		if len(labels) > 0 {
			switch resp.Header.Get("X-Engine") {
			case "Piper":
				*labels[0] = "NAS · Piper"
			case "Matcha + Piper":
				*labels[0] = "NAS · Matcha + Piper"
			}
		}
		pcm, err := matchaPCM(b)
		return pcm, resp.Header.Get("X-Infer-Ms"), err
	}
	return b, resp.Header.Get("X-TTS-Infer-Ms"), nil
}

// Only fixed public phrases are eligible. Never persist free-form answers.
func fixedPhrase(s string) bool {
	switch s {
	case "蓝牙已开启。", "蓝牙已关闭。", "目前没有提醒。", "还没有这类记忆。", "已取消。", "已记住，重新唤醒后也可以问我。", "已忘记这条内容。", "已清空全部记忆。", "已删除最近一条明确保存的记忆。", "没有找到这个编号。", "没有找到匹配的记忆。", "叮咚，时间到了。", "叮咚，该起床了。", "本次对话不会生成摘要。":
		return true
	}
	return false
}
func splitTTSChunks(text string, limit int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return []string{text}
	}
	var chunks []string
	start := 0
	for start < len(runes) {
		for start < len(runes) && unicode.IsSpace(runes[start]) {
			start++
		}
		if start >= len(runes) {
			break
		}
		if len(runes)-start <= limit {
			if part := strings.TrimSpace(string(runes[start:])); part != "" {
				chunks = append(chunks, part)
			}
			break
		}
		end := start + limit
		cut := -1
		for i := end; i > start+limit/3; i-- {
			if strings.ContainsRune("。！？.!?\n；;", runes[i-1]) {
				cut = i
				break
			}
		}
		if cut < 0 {
			for i := end; i > start+limit/3; i-- {
				if strings.ContainsRune("，,、:： ", runes[i-1]) {
					cut = i
					break
				}
			}
		}
		if cut < 0 {
			cut = end
		}
		if part := strings.TrimSpace(string(runes[start:cut])); part != "" {
			chunks = append(chunks, part)
		}
		start = cut
	}
	return chunks
}

func units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}
func cachePath(dir, prefix, text string) string {
	if dir == "" || !fixedPhrase(text) {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%x.pcm", prefix, sha256.Sum256([]byte(text))))
}
func readCache(path string) ([]byte, bool) {
	if path == "" {
		return nil, false
	}
	b, e := os.ReadFile(path)
	if e == nil && len(b) >= 4800 && len(b) <= 288000 && len(b)%2 == 0 {
		return b, true
	}
	return nil, false
}
func writeCache(path, dir string, b []byte) {
	if path != "" && len(b) >= 4800 && len(b) <= 288000 && os.MkdirAll(dir, 0700) == nil {
		if os.WriteFile(path+".tmp", b, 0600) == nil {
			_ = os.Rename(path+".tmp", path)
		}
	}
}
func (a api) speech(text, dir string) ([]byte, error) {
	return a.speechWithQuestion("", text, dir)
}
func (a api) speechWithQuestion(question, text, dir string) ([]byte, error) {
	b, _, e := a.voiceResult(question, text, dir, false)
	return b, e
}
func (a api) voiceResult(question, text, dir string, stella bool) ([]byte, string, error) {
	return a.selectedVoice(question, text, dir, stella, currentSettings())
}
func (a api) selectedVoice(question, text, dir string, stella bool, v settings) ([]byte, string, error) {
	if !v.cloud(stella) {
		endpoint := v.endpoint()
		label := "NAS · " + names[v.Engine]
		prefix := v.Engine
		path := cachePath(dir, prefix, text)
		if b, ok := readCache(path); ok {
			fmt.Println("TTS local cache hit, units saved", units(text))
			return v.adjust(b), label + "（缓存）", nil
		}
		if piperReady(endpoint) || v.Mode == "nas" || !v.Fallback {
			b, inferMs, e := localSpeech(endpoint, question, text, &label)
			if e != nil && ctx.Err() == nil && (errors.Is(e, context.DeadlineExceeded) || errors.Is(e, io.ErrUnexpectedEOF) || strings.Contains(e.Error(), "HTTP 5") || strings.Contains(e.Error(), "connection reset")) {
				fmt.Println("retry NAS speech", units(text))
				time.Sleep(250 * time.Millisecond)
				b, inferMs, e = localSpeech(endpoint, question, text, &label)
			}
			if e == nil {
				fmt.Println("TTS local", prefix, "bytes", len(b), "infer_ms", inferMs)
				writeCache(path, dir, b)
				return v.adjust(b), label, nil
			}
			piperFailure.Lock()
			piperFailure.endpoint, piperFailure.until = endpoint, time.Now().Add(45*time.Second)
			piperFailure.Unlock()
			fmt.Println("TTS local fallback:", e)
		}
		if v.Mode == "nas" || !v.Fallback {
			return nil, "", errors.New("NAS TTS unavailable")
		}
	}
	b, e := a.stellaSpeech(text, dir)
	return v.adjust(b), cloudLabel, e
}
func (a api) stellaSpeech(text, dir string) ([]byte, error) {
	path := cachePath(dir, "stella", text)
	if b, ok := readCache(path); ok {
		fmt.Println("TTS cache hit, units saved", units(text))
		return b, nil
	}
	b, e := a.cloudSpeech(text)
	if e != nil {
		return nil, e
	}
	fmt.Println("TTS estimated units", units(text))
	writeCache(path, dir, b)
	return b, nil
}
func (a api) synthesize(text string) ([]byte, error) {
	return a.speechWithQuestion("", text, speechDir)
}
func (a api) synthesizeQ(question, text string) ([]byte, error) {
	return a.speechWithQuestion(question, text, speechDir)
}
