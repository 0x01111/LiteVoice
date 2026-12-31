package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"xiaoya/internal/panel"
)

func TestStreamChatAndSpeakStartsBeforeLLMFinishes(t *testing.T) {
	firstPlayed := make(chan struct{})
	releaseSecond := make(chan struct{})

	var mu sync.Mutex
	var ttsOrder []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case chat:
			var req map[string]any
			json.NewDecoder(r.Body).Decode(&req)
			if req["stream"] != true {
				t.Errorf("expected stream=true, got %+v", req["stream"])
			}
			w.Header().Set("Content-Type", "text/event-stream")
			flusher, _ := w.(http.Flusher)

			writeDelta := func(content string) {
				b, _ := json.Marshal(map[string]any{
					"choices": []map[string]any{
						{"delta": map[string]any{"content": content}},
					},
				})
				fmt.Fprintf(w, "data: %s\n\n", b)
				if flusher != nil {
					flusher.Flush()
				}
			}

			writeDelta("第一句话先马上播出来给你听。")
			// Block the second sentence until playback of the first chunk has ALREADY begun!
			select {
			case <-releaseSecond:
			case <-time.After(3 * time.Second):
				t.Error("first chunk did not play while LLM stream was still open")
			}
			writeDelta("这是第二句更长的补充说明内容，用来验证流式衔接。")
			fmt.Fprint(w, "data: [DONE]\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case tts:
			var req map[string]string
			json.NewDecoder(r.Body).Decode(&req)
			mu.Lock()
			ttsOrder = append(ttsOrder, req["text"])
			idx := len(ttsOrder)
			mu.Unlock()
			w.Header().Set("Content-Type", "audio/pcm")
			// Tag each chunk with its 1-based index so we can verify exact playback ordering.
			chunk := bytes.Repeat([]byte{byte(idx), 0}, 2400)
			w.Write(chunk)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	a := newTestApp(srv.URL)
	// Preserve the PCM sample tags used to assert playback order.
	cfg := a.prefs.Current()
	cfg.Boost = -1
	a.prefs = panel.NewStore(cfg)

	req := map[string]any{
		"model":    "deepseek-flash",
		"messages": []map[string]string{{"role": "user", "content": "你好"}},
	}

	var playedTags []byte
	full, tool, err := a.streamChatAndSpeak("你好", req, func(pcm []byte) error {
		playedTags = append(playedTags, pcm[0])
		if len(playedTags) == 1 {
			close(firstPlayed)
			close(releaseSecond)
		}
		return nil
	})
	if err != nil || tool != "" {
		t.Fatalf("streamChatAndSpeak failed: err=%v tool=%q", err, tool)
	}
	if !strings.Contains(full, "第一句话") || !strings.Contains(full, "第二句") {
		t.Fatalf("incomplete full text: %q", full)
	}
	if len(playedTags) != 2 || playedTags[0] != 1 || playedTags[1] != 2 {
		t.Fatalf("expected ordered chunks [1 2], got %v (ttsOrder=%#v)", playedTags, ttsOrder)
	}
}

func TestStreamChatToolCallSSE(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"speaker_\"}}]}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"status\"}}]}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	a := newTestApp(srv.URL)
	full, tool, err := a.streamChatAndSpeak("设备状态", map[string]any{"model": "deepseek-flash"}, func([]byte) error {
		t.Error("playChunk should not be called when tool call is returned")
		return nil
	})
	if err != nil || full != "" || tool != "speaker_status" {
		t.Fatalf("unexpected tool result: full=%q tool=%q err=%v", full, tool, err)
	}
}
