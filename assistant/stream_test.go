package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func make8chFramesWithDC(frames int, ch6Amplitude int16, dcOffset int16) []byte {
	out := make([]byte, frames*vadFrame8chBytes)
	for i := 10; i < len(out); i += 16 {
		v := int(dcOffset)
		if (i/16)%2 == 1 {
			v -= int(ch6Amplitude)
		} else {
			v += int(ch6Amplitude)
		}
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		le.PutUint16(out[i:], uint16(int16(v)))
	}
	return out
}

func make8chFrames(frames int, ch6Amplitude int16) []byte {
	return make8chFramesWithDC(frames, ch6Amplitude, 0)
}

func TestCaptureVADSilenceExitsEarly(t *testing.T) {
	// Feed 14 seconds of silence with a +45 DC offset; VAD must ignore DC offset and exit after warmup+wait (~5.7s).
	raw := make8chFramesWithDC(700, 4, 45)
	r := bytes.NewReader(raw)
	_, err := captureVAD(r, 14)
	if !errors.Is(err, finished) {
		t.Fatalf("expected finished on silence, got %v", err)
	}
	consumedFrames := (len(raw) - r.Len()) / vadFrame8chBytes
	if consumedFrames > vadWarmupFrames+vadWaitFrames+5 {
		t.Fatalf("VAD read too many silence frames: %d", consumedFrames)
	}
}

func TestCaptureVADStopsRightAfterSpeech(t *testing.T) {
	// 12 warmup + 20 quiet + 50 speech (1.0s) + 250 trailing silence (5.0s)
	var buf bytes.Buffer
	buf.Write(make8chFrames(vadWarmupFrames, 900)) // loud tone(880) reverb during warmup -> ignored!
	buf.Write(make8chFrames(20, 5))
	buf.Write(make8chFrames(50, 220))
	buf.Write(make8chFrames(250, 5))

	raw := buf.Bytes()
	r := bytes.NewReader(raw)
	pcm, err := captureVAD(r, 14)
	if err != nil {
		t.Fatalf("unexpected VAD error: %v", err)
	}
	// Should stop ~0.9s (45 frames) after speech ends: 12 + 20 + 50 + 45 = 127 frames
	consumedFrames := (len(raw) - r.Len()) / vadFrame8chBytes
	if consumedFrames < 115 || consumedFrames > 145 {
		t.Fatalf("expected ~127 consumed frames, got %d", consumedFrames)
	}
	if len(pcm) < 30000 || len(pcm) > 70000 || len(pcm)%2 != 0 {
		t.Fatalf("unexpected pcm length: %d", len(pcm))
	}
}

func TestCaptureVADIggnoresStartupBeepAndShortClickBeforeRealQuestion(t *testing.T) {
	// Exact reproduction of the 0.38s/0.95s premature-cutoff bug:
	// 1. 10 frames of loud tone(880) tail right at start
	// 2. 30 frames (0.6s) quiet pause while user thinks
	// 3. 5 frames (0.1s) accidental click/throat-clear + 50 frames (1.0s) pause
	// 4. 60 frames (1.2s) real spoken question + 100 frames trailing silence
	var buf bytes.Buffer
	buf.Write(make8chFrames(10, 800)) // startup beep tail (inside 12-frame warmup)
	buf.Write(make8chFrames(30, 5))   // pause
	buf.Write(make8chFrames(5, 250))  // brief click (<10 frames)
	buf.Write(make8chFrames(50, 5))   // 1.0s pause -> blip resets!
	buf.Write(make8chFrames(60, 260)) // 1.2s real speech!
	buf.Write(make8chFrames(150, 5))  // trailing silence

	raw := buf.Bytes()
	r := bytes.NewReader(raw)
	pcm, err := captureVAD(r, 14)
	if err != nil {
		t.Fatalf("VAD prematurely cut off before real question: %v", err)
	}
	// Real speech is 60 frames (1.2s) + pre-roll + trail -> >= 1.4s (>= 44800 bytes)
	if len(pcm) < 44000 {
		t.Fatalf("captured click instead of real speech! pcm=%d bytes", len(pcm))
	}
}

func TestCaptureVADShortUtteranceDoesNotHang(t *testing.T) {
	// Short 0.24s utterance (12 active frames) followed by 10s of silence:
	// MUST stop after 900ms silence, NOT hang for 14s!
	var buf bytes.Buffer
	buf.Write(make8chFrames(vadWarmupFrames+15, 4))
	buf.Write(make8chFrames(12, 200))
	buf.Write(make8chFrames(500, 4))

	raw := buf.Bytes()
	r := bytes.NewReader(raw)
	pcm, err := captureVAD(r, 14)
	if err != nil {
		t.Fatalf("unexpected error on short utterance: %v", err)
	}
	consumedFrames := (len(raw) - r.Len()) / vadFrame8chBytes
	if consumedFrames > 100 {
		t.Fatalf("short utterance hung! consumed %d frames (%.2fs)", consumedFrames, float64(consumedFrames)/50.0)
	}
	if len(pcm) == 0 {
		t.Fatal("empty pcm")
	}
}

func TestCaptureVADFilters53HzPowerHumAndDetectsQuietVoice(t *testing.T) {
	// Reproduces measured Xiaoya Nano ch6 signal:
	// Continuous 53 Hz power-supply hum of amplitude 42 (raw RMS ~30) throughout 6 seconds,
	// plus a quiet far-field 500 Hz human voice of amplitude 18 (raw RMS ~12.7) from 0.8s to 1.8s.
	const totalSec = 6
	const sr = 16000
	totalSamples := totalSec * sr
	raw := make([]byte, totalSamples*16)
	for s := 0; s < totalSamples; s++ {
		tm := float64(s) / float64(sr)
		val := 42.0 * math.Sin(2*math.Pi*53.0*tm)
		if tm >= 0.8 && tm <= 1.8 {
			val += 18.0 * math.Sin(2*math.Pi*500.0*tm)
		}
		le.PutUint16(raw[s*16+10:], uint16(int16(math.Round(val))))
	}
	r := bytes.NewReader(raw)
	pcm, err := captureVAD(r, 14)
	if err != nil {
		t.Fatalf("failed to detect quiet voice over 53Hz hum: %v", err)
	}
	consumedSec := float64(len(raw)-r.Len()) / float64(sr*16)
	// Should stop ~0.84s after t=1.8s -> around t=2.65s (well before 6.0s!)
	if consumedSec < 2.3 || consumedSec > 3.2 {
		t.Fatalf("expected stop around ~2.65s, stopped at %.2fs", consumedSec)
	}
	if len(pcm) < 32000 {
		t.Fatalf("captured pcm too short: %d", len(pcm))
	}
}

func TestSentenceSplitterFirstChunkFastAndDecimalsSafe(t *testing.T) {
	var sp sentenceSplitter
	var got []string
	for _, d := range []string{
		"圆周率约等于3.14，",
		"今天天气不错，我们出去走走吧。",
		"第二句再补一点详细说明，",
		"确保不会切得太碎。",
		"最后一句收尾",
	} {
		got = append(got, sp.Push(d)...)
	}
	got = append(got, sp.Flush()...)

	if len(got) < 3 {
		t.Fatalf("expected >=3 chunks, got %#v", got)
	}
	if !strings.Contains(got[0], "3.14") {
		t.Fatalf("decimal 3.14 should stay intact in first chunk: %#v", got)
	}
	joined := strings.Join(got, "")
	if !strings.Contains(joined, "最后一句收尾") {
		t.Fatalf("missing trailing flush: %#v", got)
	}
}

func TestStreamChatAndSpeakStartsBeforeLLMFinishes(t *testing.T) {
	// Preserve the PCM sample tags used to assert playback order.
	prevSettings := activeSettings.Load()
	cfg := currentSettings()
	cfg.Boost = -1
	activeSettings.Store(&cfg)
	defer activeSettings.Store(prevSettings)
	prevLocal := localTTSURL
	localTTSURL = ""
	defer func() { localTTSURL = prevLocal }()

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

	a := api{"dummy", srv.URL}
	req := map[string]any{
		"model":    "deepseek-flash",
		"messages": []message{{"role": "user", "content": "你好"}},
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

	a := api{"dummy", srv.URL}
	full, tool, err := a.streamChatAndSpeak("设备状态", map[string]any{"model": "deepseek-flash"}, func([]byte) error {
		t.Error("playChunk should not be called when tool call is returned")
		return nil
	})
	if err != nil || full != "" || tool != "speaker_status" {
		t.Fatalf("unexpected tool result: full=%q tool=%q err=%v", full, tool, err)
	}
}
