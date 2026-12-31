package speech

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"xiaoya/internal/audio"
)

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

var localTTSClient = &http.Client{
	Timeout: 25 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func LoadURL(path string) string {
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

func Local(ctx context.Context, endpoint, question, text string, labels ...*string) ([]byte, string, error) {
	payload := map[string]any{
		"text":        text,
		"voice":       "auto",
		"format":      "pcm",
		"sample_rate": 24000,
	}
	engine := Engine(endpoint)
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
	budget := time.Duration(min(22, 6+Units(text)/10)) * time.Second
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
		pcm, err := MatchaPCM(b)
		return pcm, resp.Header.Get("X-Infer-Ms"), err
	}
	return b, resp.Header.Get("X-TTS-Infer-Ms"), nil
}

// The lab selects its model in JSON and returns Python wave's 44-byte PCM header.
func Engine(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil && names[u.Query().Get("model")] != "" {
		return u.Query().Get("model")
	}
	return "piper"
}

func MatchaPCM(w []byte) ([]byte, error) {
	if len(w) < 48 || string(w[:4]) != "RIFF" || string(w[8:16]) != "WAVEfmt " ||
		binary.LittleEndian.Uint32(w[16:]) != 16 || binary.LittleEndian.Uint16(w[20:]) != 1 || binary.LittleEndian.Uint16(w[22:]) != 1 ||
		binary.LittleEndian.Uint16(w[34:]) != 16 || string(w[36:40]) != "data" ||
		int(binary.LittleEndian.Uint32(w[40:])) != len(w)-44 || len(w)%2 != 0 {
		return nil, errors.New("unexpected Matcha WAV")
	}
	rate := int(binary.LittleEndian.Uint32(w[24:]))
	if rate != 22050 && rate != 16000 && rate != 44100 && rate != 24000 {
		return nil, errors.New("unsupported sample rate")
	}
	frames := int(int64(len(w)-44) * 12000 / int64(rate))
	if frames < 2400 || frames > 2400000 {
		return nil, errors.New("invalid Matcha length")
	}
	return audio.Resample(w[44:], rate, 24000), nil
}
