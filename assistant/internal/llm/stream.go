package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Stream calls /chat/completions with stream=true and emits text deltas via onDelta.
// It also seamlessly handles plain non-streaming JSON responses (for tests and fallbacks).
func (a Client) Stream(c context.Context, request map[string]any, onDelta func(string)) (fullText, toolName string, err error) {
	reqCopy := make(map[string]any, len(request)+1)
	for k, v := range request {
		reqCopy[k] = v
	}
	reqCopy["stream"] = true
	body, err := json.Marshal(reqCopy)
	if err != nil {
		return "", "", err
	}
	fmt.Println(chat)
	r, err := http.NewRequestWithContext(c, "POST", a.Base+chat, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	r.Header.Set("Authorization", "Bearer "+a.Key)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "text/event-stream, application/json")

	resp, err := streamHTTPClient.Do(r)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("%s HTTP %d", chat, resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") && !strings.Contains(ct, "event-stream") {
		return parseFullChatJSON(resp.Body, onDelta)
	}

	br := bufio.NewReaderSize(resp.Body, 8192)
	// Peek first non-space byte to auto-detect plain JSON even if Content-Type was omitted.
	var firstByte byte
	for {
		b, pe := br.Peek(1)
		if pe != nil {
			if errors.Is(pe, io.EOF) {
				return "", "", errors.New("no answer")
			}
			return "", "", pe
		}
		if b[0] == ' ' || b[0] == '\t' || b[0] == '\r' || b[0] == '\n' {
			_, _ = br.ReadByte()
			continue
		}
		firstByte = b[0]
		break
	}
	if firstByte == '{' {
		return parseFullChatJSON(br, onDelta)
	}

	var textBuf strings.Builder
	var toolBuf strings.Builder
	scanner := bufio.NewScanner(br)
	scanner.Buffer(make([]byte, 0, 16384), 256*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Function struct {
							Name string `json:"name"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(payload), &chunk) != nil || len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if len(d.ToolCalls) > 0 && d.ToolCalls[0].Function.Name != "" {
			toolBuf.WriteString(d.ToolCalls[0].Function.Name)
		}
		if d.Content != "" {
			textBuf.WriteString(d.Content)
			if onDelta != nil {
				onDelta(d.Content)
			}
		}
	}
	if se := scanner.Err(); se != nil {
		return textBuf.String(), toolBuf.String(), se
	}
	return textBuf.String(), toolBuf.String(), nil
}

func parseFullChatJSON(r io.Reader, onDelta func(string)) (string, string, error) {
	b, err := io.ReadAll(io.LimitReader(r, 1024*1024))
	if err != nil {
		return "", "", err
	}
	var c struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Calls   []struct {
					Function struct {
						Name string `json:"name"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(b, &c) != nil || len(c.Choices) == 0 {
		return "", "", errors.New("no answer")
	}
	if len(c.Choices[0].Message.Calls) > 0 {
		return "", c.Choices[0].Message.Calls[0].Function.Name, nil
	}
	text := c.Choices[0].Message.Content
	if text != "" && onDelta != nil {
		onDelta(text)
	}
	return text, "", nil
}
