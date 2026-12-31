package app

import (
	"context"
	"strings"
	"unicode"

	"xiaoya/internal/panel"
	"xiaoya/internal/speech"
)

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

func (a *App) speechClient() speech.Client {
	return speech.Client{Post: func(c context.Context, body []byte) ([]byte, error) {
		return a.api.post(c, tts, "application/json", body)
	}}
}

func (a *App) selectedVoice(c context.Context, question, text, dir string, stella bool, v panel.Settings) ([]byte, string, error) {
	b, source, err := a.speechClient().Synthesize(c, question, text, dir, speech.Options{
		Engine: v.Engine, Endpoint: v.Endpoint(a.prefs.LocalURL), Mode: v.Mode, Cloud: v.Cloud(stella), Fallback: v.Fallback,
	})
	return v.Adjust(b), source, err
}

func (a *App) synthesize(text string) ([]byte, error) {
	b, _, err := a.selectedVoice(a.ctx, "", text, a.speechDir, false, a.prefs.Current())
	return b, err
}

func (a *App) turnSpeech(text string, stella bool) ([]byte, error) {
	if stella {
		return a.speechClient().Stella(a.ctx, text, a.speechDir)
	}
	return a.synthesize(text)
}
