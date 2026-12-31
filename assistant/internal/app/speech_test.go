package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"xiaoya/internal/panel"
	"xiaoya/internal/speech"
)

func TestSpeechSavings(t *testing.T) {
	var n atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 4800))
	}))
	defer s.Close()
	d := t.TempDir()
	a := newTestApp(s.URL)
	for _, v := range []string{"蓝牙已开启。", "蓝牙已开启。", "私人对话", "私人对话"} {
		if _, _, e := a.selectedVoice(context.Background(), "", v, d, false, a.prefs.Current()); e != nil {
			t.Fatal(e)
		}
	}
	files, _ := os.ReadDir(d)
	if n.Load() != 3 || len(files) != 1 || speech.Units("你好 Sam") != 8 {
		t.Fatal(n.Load(), files)
	}
}

func TestLocalTTSPrimaryAndCache(t *testing.T) {
	var localCalls, cloudCalls atomic.Int32
	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localCalls.Add(1)
		var req map[string]any
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		if req["format"] != "pcm" || req["sample_rate"] != float64(24000) || req["voice"] != "auto" {
			t.Errorf("unexpected req: %+v", req)
		}
		w.Header().Set("Content-Type", "audio/pcm")
		w.Header().Set("X-TTS-Infer-Ms", "123")
		w.Write(make([]byte, 9600))
	}))
	defer localSrv.Close()

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudCalls.Add(1)
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 4800))
	}))
	defer cloudSrv.Close()

	d := t.TempDir()
	a := newTestApp(cloudSrv.URL)
	a.prefs.LocalURL = localSrv.URL + "/tts"
	for _, v := range []string{"蓝牙已开启。", "蓝牙已开启。", "自由回答内容", "自由回答内容"} {
		b, _, e := a.selectedVoice(context.Background(), "", v, d, false, a.prefs.Current())
		if e != nil || len(b) != 9600 {
			t.Fatal(e, len(b))
		}
	}
	files, _ := os.ReadDir(d)
	if cloudCalls.Load() != 0 || localCalls.Load() != 3 || len(files) != 1 || !strings.HasPrefix(files[0].Name(), a.prefs.Current().Engine+"-") {
		t.Fatalf("cloud=%d local=%d files=%v", cloudCalls.Load(), localCalls.Load(), files)
	}
}

func TestLocalTTSFallbackToCloud(t *testing.T) {
	var cloudCalls atomic.Int32
	badLocal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer badLocal.Close()

	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloudCalls.Add(1)
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 4800))
	}))
	defer cloudSrv.Close()

	d := t.TempDir()
	a := newTestApp(cloudSrv.URL)
	a.prefs.LocalURL = badLocal.URL + "/tts"
	b, source, e := a.selectedVoice(context.Background(), "", "蓝牙已开启。", d, false, a.prefs.Current())
	if source != speech.CloudLabel {
		t.Fatal(source)
	}
	if e != nil || len(b) != 4800 || cloudCalls.Load() != 1 {
		t.Fatalf("fallback failed: err=%v len=%d cloud=%d", e, len(b), cloudCalls.Load())
	}
	files, _ := os.ReadDir(d)
	if len(files) != 1 || !strings.HasPrefix(files[0].Name(), "stella-") {
		t.Fatalf("expected stella cache on fallback, got %v", files)
	}
}

func TestLoadTTSURL(t *testing.T) {
	d := t.TempDir()
	if got := speech.LoadURL(filepath.Join(d, "missing")); got != "" {
		t.Fatal(got)
	}
	p := filepath.Join(d, "tts-url")
	os.WriteFile(p, []byte("  http://nas.example:5052/tts \n"), 0600)
	if got := speech.LoadURL(p); got != "http://nas.example:5052/tts" {
		t.Fatal(got)
	}
	os.WriteFile(p, []byte("file:///etc/passwd\n"), 0600)
	if got := speech.LoadURL(p); got != "" {
		t.Fatal(got)
	}
}

func TestLocalTTSForwardsQuestionOnlyToNAS(t *testing.T) {
	var seenLocal []map[string]any
	localSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		seenLocal = append(seenLocal, req)
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 9600))
	}))
	defer localSrv.Close()

	d := t.TempDir()
	a := newTestApp("http://127.0.0.1:1")
	a.prefs.LocalURL = localSrv.URL + "/tts"
	if _, _, e := a.selectedVoice(context.Background(), "今天星期几？", "今天是星期日。", d, false, a.prefs.Current()); e != nil {
		t.Fatal(e)
	}
	if _, _, e := a.selectedVoice(context.Background(), "", "叮咚，时间到了。", d, false, a.prefs.Current()); e != nil {
		t.Fatal(e)
	}
	if len(seenLocal) != 2 {
		t.Fatalf("expected 2 local calls, got %d", len(seenLocal))
	}
	if seenLocal[0]["question"] != "今天星期几？" || seenLocal[0]["text"] != "今天是星期日。" {
		t.Fatalf("unexpected first payload: %+v", seenLocal[0])
	}
	if _, exists := seenLocal[1]["question"]; exists {
		t.Fatalf("expected no question field for system phrase, got %+v", seenLocal[1])
	}

	// Verify DeepSeek cloud fallback never receives question field
	badLocal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer badLocal.Close()

	var cloudPayload map[string]any
	cloudSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&cloudPayload)
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 4800))
	}))
	defer cloudSrv.Close()

	a = newTestApp(cloudSrv.URL)
	a.prefs.LocalURL = badLocal.URL + "/tts"
	if _, _, e := a.selectedVoice(context.Background(), "你好吗？", "我很好。", d, false, a.prefs.Current()); e != nil {
		t.Fatal(e)
	}
	if _, exists := cloudPayload["question"]; exists {
		t.Fatalf("cloud payload must not include question: %+v", cloudPayload)
	}
}

func TestCloudSpeechChunkingAndRetry(t *testing.T) {
	longText := strings.Repeat("今天我们来练习一段实用的英语口语对话，你可以先听我读一遍再跟着说。", 6)
	chunks := speech.SplitChunks(longText, 120)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
	for _, c := range chunks {
		if len([]rune(c)) > 120 {
			t.Fatalf("chunk exceeded limit: %d runes", len([]rune(c)))
		}
	}

	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			http.Error(w, "transient", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "audio/pcm")
		w.Write(make([]byte, 4800))
	}))
	defer srv.Close()

	a := newTestApp(srv.URL)
	b, e := a.speechClient().Cloud(context.Background(), longText)
	if e != nil {
		t.Fatalf("expected retry+chunking to succeed, got err=%v", e)
	}
	if int(calls.Load()) != len(chunks)+1 || len(b) != len(chunks)*4800 {
		t.Fatalf("calls=%d len=%d chunks=%d", calls.Load(), len(b), len(chunks))
	}
}

func TestHybridVoice(t *testing.T) {
	for _, c := range []struct {
		role, q    string
		prev, want bool
	}{
		{"default", "今天吃什么", false, false}, {"english", "你好", false, true}, {"story", "小兔子", false, true},
		{"default", "讲一个睡前故事", false, true}, {"default", "继续讲", true, true}, {"default", "现在几点", true, false},
		{"default", "苹果用英语怎么说", false, true}, {"default", "Good morning!", false, true},
	} {
		if preferStella(c.role, c.q, c.prev) != c.want {
			t.Errorf("wrong voice for %v", c)
		}
	}
}

func TestMatchaLab(t *testing.T) {
	wav := make([]byte, 44+44100)
	copy(wav, "RIFF")
	copy(wav[8:], "WAVEfmt ")
	le.PutUint32(wav[16:], 16)
	le.PutUint16(wav[20:], 1)
	le.PutUint16(wav[22:], 1)
	le.PutUint32(wav[24:], 22050)
	le.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	le.PutUint32(wav[40:], 44100)
	le.PutUint16(wav[44:], 65535)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var d map[string]any
		if json.NewDecoder(r.Body).Decode(&d) != nil || r.URL.RequestURI() != "/tts" || d["model"] != "matcha" || d["question"] != nil || d["text"] != "你好" {
			t.Error("bad request")
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Header().Set("X-Infer-Ms", "290")
		w.Write(wav)
	}))
	defer srv.Close()
	a := newTestApp("")
	a.prefs.LocalURL = srv.URL + "/tts?model=matcha"
	_, source, e := a.selectedVoice(context.Background(), "private", "你好", "", false, a.prefs.Current())
	if e != nil || source != "NAS · Matcha" {
		t.Fatal(source, e)
	}
	pcm, ms, err := speech.Local(context.Background(), srv.URL+"/tts?model=matcha", "private", "你好")
	if err != nil || len(pcm) != 48000 || le.Uint16(pcm) != 65535 || ms != "290" {
		t.Fatal(err, len(pcm), ms)
	}
	if _, err := speech.MatchaPCM(wav[:500]); err == nil {
		t.Fatal("accepted truncated wav")
	}
}

func TestNoCloud(t *testing.T) {
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	v := panel.Settings{Mode: "nas", Engine: "piper", Legacy: bad.URL, Speed: 100, Fallback: true}
	cloud := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected cloud") }))
	defer cloud.Close()
	a := newTestApp(cloud.URL)
	if _, _, e := a.selectedVoice(context.Background(), "", "你好", "", true, v); e == nil {
		t.Fatal("expected error")
	}
}
