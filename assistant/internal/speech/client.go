package speech

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const CloudLabel = "DeepSeek · Stella"

var names = map[string]string{"piper": "Piper", "matcha": "Matcha"}

type Client struct {
	Post func(context.Context, []byte) ([]byte, error)
}
type Options struct {
	Engine, Endpoint, Mode string
	Cloud, Fallback        bool
}

func (a Client) Synthesize(ctx context.Context, question, text, dir string, v Options) ([]byte, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if !v.Cloud {
		endpoint := v.Endpoint
		label := "NAS · " + names[v.Engine]
		prefix := v.Engine
		path := cachePath(dir, prefix, text)
		if b, ok := readCache(path); ok {
			fmt.Println("TTS local cache hit, units saved", Units(text))
			return b, label + "（缓存）", nil
		}
		if piperReady(endpoint) || v.Mode == "nas" || !v.Fallback {
			b, inferMs, e := Local(ctx, endpoint, question, text, &label)
			if e != nil && ctx.Err() == nil && (errors.Is(e, context.DeadlineExceeded) || errors.Is(e, io.ErrUnexpectedEOF) || strings.Contains(e.Error(), "HTTP 5") || strings.Contains(e.Error(), "connection reset")) {
				fmt.Println("retry NAS speech", Units(text))
				if err := waitRetry(ctx); err != nil {
					return nil, "", err
				}
				b, inferMs, e = Local(ctx, endpoint, question, text, &label)
			}
			if e == nil {
				fmt.Println("TTS local", prefix, "bytes", len(b), "infer_ms", inferMs)
				writeCache(path, dir, b)
				return b, label, nil
			}
			if err := ctx.Err(); err != nil {
				return nil, "", err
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
	b, e := a.Stella(ctx, text, dir)
	return b, CloudLabel, e
}

func waitRetry(ctx context.Context) error {
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
