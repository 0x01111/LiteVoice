package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Keep the reference only for this wake session. This is not authentication.
func voiceEmbedding(p []byte) []float64 {
	if historyHTTP == nil || len(p) < 32000 {
		return nil
	}
	if len(p) > 160000 {
		p = p[:160000]
	}
	b, err := nasPost("/voice", p)
	if err != nil {
		return nil
	}
	var v []float64
	if json.Unmarshal(b, &v) != nil || len(v) != 192 {
		return nil
	}
	return v
}
func sameSpeaker(a, b []float64) bool {
	if len(a) != 192 || len(b) != 192 {
		return false
	}
	score := 0.0
	for i := range a {
		score += a[i] * b[i]
	}
	return score >= 0.47
}
func speakerAction(q string) int {
	switch strings.Trim(strings.TrimSpace(q), "。！？，,.!? ") {
	case "锁定我的声音", "请锁定我的声音", "小雅锁定我的声音":
		return 1
	case "解除声音锁定", "取消声音锁定", "解除声纹锁定":
		return -1
	}
	return 0
}

var errNoHistory = errors.New("NAS voice unavailable")

func speakerTrial() error {
	if !setupHistory() {
		return errNoHistory
	}
	p, err := os.ReadFile("voice-trial.pcm")
	if err != nil {
		return err
	}
	now := time.Now()
	if len(voiceEmbedding(p)) != 192 {
		return errNoHistory
	}
	fmt.Println("VOICE_OK", time.Since(now))
	return nil
}
