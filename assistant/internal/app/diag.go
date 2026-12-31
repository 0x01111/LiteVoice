package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"xiaoya/internal/audio"
	"xiaoya/internal/conversation"
	"xiaoya/internal/reminder"
	"xiaoya/internal/speech"
)

func (a *App) runLocalCommand(action string) (bool, error) {
	switch action {
	case "profile-check":
		m := conversation.NewStore(a.cfg.MemoryFile)
		l, e := m.Inspect()
		if e != nil {
			return true, e
		}
		r, _ := m.Command(new(conversation.Session), "我叫什么名字？")
		fmt.Println("name available", conversation.SavedName(l) != "" && strings.Contains(r, conversation.SavedName(l)), "notes", len(l.Notes))
		return true, nil
	case "play-farewell":
		return true, a.playFarewell()
	case "memory-test":
		return true, conversation.SelfTest()
	case "wake-test":
		return true, a.listen(true)
	case "local-test":
		_, e := a.record(2)
		fmt.Println("factory restored", owner())
		return true, e
	case "check":
		if !owner() {
			return true, errors.New("mic owner unavailable")
		}
		f, e := os.Open(a.cfg.WakeLog)
		if e != nil {
			return true, e
		}
		f.Close()
		if len(audio.Wave(nil, 16000)) != 44 {
			return true, errors.New("WAV header")
		}
		fmt.Println("DEVICE_OK")
		return true, a.tone(660)
	case "weather-check":
		t := a.makeTools()
		for _, q := range []string{"今天天气怎么样", "明天天气怎么样", "广州天气"} {
			fmt.Println(t.direct(a.ctx, a.synthesize, q))
		}
		return true, nil
	case "voice-trial":
		return true, a.openNAS().SpeakerTrial(a.ctx, "voice-trial.pcm")
	case "tts-check", "tts-preview":
		u := speech.LoadURL(a.cfg.TTSURLFile)
		if u == "" {
			return true, errors.New("tts-url not configured")
		}
		text := "你好，小雅。"
		if action == "tts-preview" {
			text = "你好，我是小雅。今天换了一个新声音，你听起来觉得怎么样？"
		}
		b, inferMs, e := speech.Local(a.ctx, u, "", text)
		if e != nil {
			return true, e
		}
		fmt.Println("TTS_LOCAL_OK", speech.Engine(u), "bytes", len(b), "infer_ms", inferMs)
		if action == "tts-preview" {
			return true, a.play(b)
		}
		return true, nil
	case "probe":
		r, e := a.http.Get(a.cfg.APIBase + "/models")
		if e != nil {
			return true, e
		}
		defer r.Body.Close()
		fmt.Println("HTTPS", r.StatusCode)
		return true, nil
	}
	return false, nil
}

func (a *App) runAPICommand(action string) (bool, error) {
	switch action {
	case "stream-check":
		t0 := time.Now()
		req := map[string]any{
			"model":      "deepseek-flash",
			"thinking":   map[string]string{"type": "disabled"},
			"max_tokens": 120,
			"messages": []conversation.Message{
				{"role": "system", "content": "用两句简短的中文回答。"},
				{"role": "user", "content": "你好，介绍一下你自己。"},
			},
		}
		var chunks []string
		full, tool, err := a.streamChatAndSpeak("你好，介绍一下你自己。", req, func(pcm []byte) error {
			if len(chunks) == 0 {
				fmt.Printf("FIRST_AUDIO at %.2fs (%d bytes)\n", time.Since(t0).Seconds(), len(pcm))
			}
			chunks = append(chunks, fmt.Sprintf("%dB", len(pcm)))
			return nil
		})
		if err != nil {
			return true, err
		}
		fmt.Printf("STREAM_OK total=%.2fs chunks=%v tool=%q runes=%d\n", time.Since(t0).Seconds(), chunks, tool, len([]rune(full)))
		return true, nil
	case "hybrid-check":
		for _, sample := range []struct{ role, text string }{
			{"default", "今天是个好日子。"}, {"english", "Good morning!"}, {"story", "小兔子回家了。"},
		} {
			start := time.Now()
			pcm, err := a.turnSpeech(sample.text, preferStella(sample.role, sample.text, false))
			if err != nil {
				return true, err
			}
			fmt.Println(sample.role, len(pcm), time.Since(start))
		}
		return true, nil
	case "cloud-tts-check":
		samples := []string{
			"你好，小雅。",
			"Sure! Let's practice English together. How is your morning going so far? You can tell me what you had for breakfast today.",
			"好的，今天天气很不错。我们可以先聊一聊你早上吃了什么，或者今天有什么计划。如果你准备好了，试着用英语说一句简单的开场白吧，比如 Good morning, today I plan to read a book and take a walk in the park. 说完我来帮你润色一下更地道的表达。",
		}
		for i, txt := range samples {
			t0 := time.Now()
			b, err := a.speechClient().Cloud(a.ctx, txt)
			if err != nil {
				fmt.Printf("sample %d (%d runes): ERR %v (%.2fs)\n", i+1, len([]rune(txt)), err, time.Since(t0).Seconds())
			} else {
				fmt.Printf("sample %d (%d runes): OK bytes=%d (%.2fs)\n", i+1, len([]rune(txt)), len(b), time.Since(t0).Seconds())
			}
		}
		return true, nil
	case "set-alarm":
		if shell("pidof assistant") != fmt.Sprint(os.Getpid()) {
			return true, errors.New("stop listener before editing schedule")
		}
		raw, err := os.ReadFile("alarm-input.txt")
		if err != nil {
			return true, err
		}
		t := a.makeTools()
		msg := t.jobs.Request(a.synthesize, strings.TrimSpace(string(raw)), t.now())
		if !strings.HasPrefix(msg, "已设置") && !strings.HasPrefix(msg, "已存在") {
			return true, fmt.Errorf("alarm rejected: %s", msg)
		}
		fmt.Println(msg)
		return true, nil
	case "check-tools":
		return true, a.checkTools()
	case "memory-demo":
		return true, a.memoryDemo()
	case "demo-dialog":
		i := 0
		e := a.runConversation(2, func(int) ([]byte, error) { i++; return os.ReadFile(fmt.Sprintf("sample%d.pcm", i)) }, a.play)
		if e == finished {
			fmt.Println("DIALOG_OK")
			return true, nil
		}
		return true, e
	case "prepare-farewell":
		return true, a.prepareFarewell()
	case "demo":
		p, e := os.ReadFile("demo.pcm")
		if e != nil {
			return true, e
		}
		b, e := a.answer(p)
		if e != nil {
			return true, e
		}
		fmt.Println("reply bytes", len(b))
		return true, a.play(b)
	}
	return false, nil
}

// Run with isolated data, leaving the active agenda and mixer unchanged.
func (a *App) checkTools() error {
	dir, e := os.MkdirTemp(".", "check-tools-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	t := a.makeTools()
	t.jobs = reminder.New(dir)
	a.tools = t
	fmt.Println(t.status())
	p, e := os.ReadFile("demo.pcm")
	if e != nil {
		return e
	}
	b, e := a.answer(p)
	if e != nil {
		return e
	}
	if e = a.play(b); e != nil {
		return e
	}
	v := t.direct(a.ctx, a.synthesize, "五秒后提醒我测试完成")
	if !strings.HasPrefix(v, "已设置") {
		return fmt.Errorf("test reminder not created")
	}
	g := reminder.New(dir)
	for i := 0; i < 10 && !g.Due(deviceNow()); i++ {
		time.Sleep(time.Second)
	}
	ok := false
	g.Fire(deviceNow(), func(b []byte) error {
		if len(b) == 0 {
			return fmt.Errorf("empty")
		}
		e := a.play(b)
		ok = e == nil
		return e
	})
	if !ok || !g.Empty() {
		return fmt.Errorf("reminder test failed")
	}
	fmt.Println("REMINDER_OK")
	return nil
}

// Optional hardware integration check. Only synthetic inputs, no microphone.
func (a *App) memoryDemo() error {
	dir, e := os.MkdirTemp(".", "demo-memory-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "sample")
	a.memories = conversation.NewStore(path)
	defer func() { a.memories = nil }()
	for i := 1; i <= 2; i++ {
		p, e := os.ReadFile(fmt.Sprintf("sample%d.pcm", i))
		if e != nil {
			return e
		}
		s := new(conversation.Session)
		if _, e = a.respond(p, s); e != nil {
			return e
		}
		l, e := a.memories.Inspect()
		if e != nil || len(l.Notes) != 1 || !strings.Contains(l.Notes[0].Text, "蓝色") {
			return errors.New("demo save failed")
		}
		if i == 2 {
			if len(s.Turns) != 2 || !strings.Contains(s.Turns[1]["content"], "蓝色") {
				return errors.New("demo recall failed")
			}
			fmt.Println("CROSS_SESSION_OK")
		}
		a.memories = conversation.NewStore(path)
	}
	return nil
}
