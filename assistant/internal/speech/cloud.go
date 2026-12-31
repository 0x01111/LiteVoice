package speech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

func SplitChunks(text string, limit int) []string {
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

func Units(s string) int {
	n := 0
	for _, r := range s {
		n++
		if unicode.Is(unicode.Han, r) {
			n++
		}
	}
	return n
}

func (a Client) Stella(ctx context.Context, text, dir string) ([]byte, error) {
	path := cachePath(dir, "stella", text)
	if b, ok := readCache(path); ok {
		fmt.Println("TTS cache hit, units saved", Units(text))
		return b, nil
	}
	b, e := a.Cloud(ctx, text)
	if e != nil {
		return nil, e
	}
	fmt.Println("TTS estimated units", Units(text))
	writeCache(path, dir, b)
	return b, nil
}

func (a Client) cloudSpeechOnce(ctx context.Context, text string) ([]byte, error) {
	body, _ := json.Marshal(map[string]string{"text": text, "format": "pcm", "voice_id": "stella"})
	b, e := a.Post(ctx, body)
	if e == nil && len(b)%2 != 0 {
		return nil, errors.New("incomplete PCM")
	}
	return b, e
}

func (a Client) Cloud(ctx context.Context, text string) ([]byte, error) {
	chunks := SplitChunks(text, 120)
	var out []byte
	for _, chunk := range chunks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b, e := a.cloudSpeechOnce(ctx, chunk)
		if e != nil {
			fmt.Println("TTS cloud retry:", e)
			if err := waitRetry(ctx); err != nil {
				return nil, err
			}
			b, e = a.cloudSpeechOnce(ctx, chunk)
			if e != nil {
				return nil, e
			}
		}
		if len(out)+len(b) > 4800000 {
			break
		}
		out = append(out, b...)
	}
	if len(out) == 0 {
		return nil, errors.New("empty TTS audio")
	}
	return out, nil
}
