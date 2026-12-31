package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"
)

// Match the full utterance so a translation request can mention an exit phrase.
func endConversation(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	if strings.HasSuffix(raw, "?") || strings.HasSuffix(raw, "？") {
		return false
	}
	v := strings.ToLower(strings.Join(strings.Fields(raw), " "))
	v = strings.Trim(v, "，。！!.,、…~～；; ")
	v = strings.NewReplacer("’", "'", "-", " ", "，", " ", ",", " ").Replace(v)
	v = strings.Join(strings.Fields(v), " ")
	switch v {
	case "end conversation", "end the conversation", "stop listening", "goodbye", "good bye", "bye", "bye bye", "that's all", "that is all", "that's it", "we're done", "see you", "see you later", "thanks that's all", "that's all thank you":
		return true
	}
	v = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, v)
	for _, prefix := range []string{"小雅小雅", "小雅", "好的", "好吧", "好", "嗯", "那就", "那", "请帮我", "请"} {
		if strings.HasPrefix(v, prefix) && len(v) > len(prefix) {
			rest := strings.TrimPrefix(v, prefix)
			if chineseExit(rest) {
				return true
			}
		}
	}
	return chineseExit(v)
}

func chineseExit(v string) bool {
	v = strings.TrimSuffix(v, "谢谢你")
	v = strings.TrimSuffix(v, "谢谢")
	v = strings.TrimSuffix(v, "小雅")
	switch v {
	case "结束对话", "退出对话", "停止对话", "结束聊天", "停止聊天", "结束本次对话", "结束这次对话", "结束会话", "结束对话吧", "结束聊天吧", "结束吧", "退出吧",
		"再见", "再见了", "拜拜", "拜拜了", "下次见", "下次再聊", "回头聊", "回头再聊", "改天再聊", "下次聊", "晚安",
		"好了", "好啦", "不用了", "不需要了", "没事了", "没别的了", "没有了", "没问题了", "不用回答了", "不用说了", "别说了", "别说了吧", "停一下", "停下吧", "退下吧", "休息吧", "去休息吧",
		"先这样", "先这样吧", "就这样", "就这样吧", "就先这样", "就先这样吧", "先到这里", "先到这儿", "先到这吧", "到此为止", "今天就到这里", "今天就到这儿", "今天就这样吧", "今天先到这里",
		"不聊了", "先不聊了", "不说了", "先不说了", "聊到这里", "聊到这儿", "就聊到这里", "就聊到这儿", "先聊到这儿", "先聊到这里", "今天就聊到这里", "今天就聊到这儿":
		return true
	}
	return false
}

const (
	farewellText = "对话结束，下次再聊。"
	farewellFile = "farewell-stella-v1.pcm"
)

var spokenExit = fmt.Errorf("voice: %w", finished)

func (a *App) farewellPath() string {
	if a.cfg.FarewellFile != "" {
		return a.cfg.FarewellFile
	}
	return farewellFile
}

func (a *App) cachedFarewell() ([]byte, error) {
	b, e := os.ReadFile(a.farewellPath())
	if e != nil {
		return nil, e
	}
	if len(b) < 24000 || len(b) > 480000 || len(b)%2 != 0 {
		return nil, errors.New("invalid farewell audio")
	}
	return b, nil
}

func (a *App) prepareFarewell() error {
	if _, e := a.cachedFarewell(); e == nil {
		return nil
	}
	b, e := a.synthesize(farewellText)
	if e != nil {
		return e
	}
	if len(b) < 24000 || len(b) > 480000 || len(b)%2 != 0 {
		return errors.New("bad speech length")
	}
	f, e := os.CreateTemp(".", "farewell-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), a.farewellPath())
}

func (a *App) playFarewell() error {
	b, e := a.cachedFarewell()
	if e != nil {
		return a.tone(390)
	}
	return a.play(b)
}
