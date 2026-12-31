package app

import (
	"errors"
	"fmt"
	"time"

	"xiaoya/internal/audio"
	"xiaoya/internal/conversation"
	"xiaoya/internal/nas"
)

func (a *App) runConversation(limit int, capture func(int) ([]byte, error), speak func([]byte) error) error {
	var h conversation.Session
	if a.memories != nil {
		defer a.memories.Summarize(a.summarize, &h)
	}
	for i := 0; i < limit; i++ {
		if a.ctx.Err() != nil {
			return a.ctx.Err()
		}
		fmt.Println("listening", i+1)
		p, e := capture(8)
		if e != nil {
			return e
		}
		b, e := a.respond(p, &h)
		if e != nil {
			return e
		}
		if e = speak(b); e != nil {
			return e
		}
		if i+1 < limit {
			time.Sleep(350 * time.Millisecond)
		}
	}
	return finished
}

func (a *App) turn(limit int) error {
	var h conversation.Session
	if a.memories != nil {
		defer a.memories.Summarize(a.summarize, &h)
	}
	defer waitOwner()
	var e error = finished
	for i := 0; i < limit; i++ {
		if a.ctx.Err() != nil {
			e = a.ctx.Err()
			break
		}
		fmt.Println("listening", i+1)
		p, ce := a.recordVAD(14)
		if ce != nil {
			e = ce
			break
		}
		if h.Speaker != nil {
			if v := a.nas.VoiceEmbedding(a.ctx, p); v == nil {
				fmt.Println("speaker check unavailable or too short")
				_ = a.tone(390)
				continue
			} else if !nas.SameSpeaker(h.Speaker, v) {
				fmt.Println("speaker ignored")
				continue
			}
		}
		tResp := time.Now()
		firstChunk := true
		player := audio.NewPlayer(a.ctx, &a.audioLock)
		re := a.respondStream(p, &h, func(b []byte) error {
			if firstChunk {
				firstChunk = false
				fmt.Printf("first audio %.2fs (%d bytes)\n", time.Since(tResp).Seconds(), len(b))
			}
			return player.WriteChunk(b)
		})
		pe := player.Close()
		if re != nil {
			e = re
			break
		}
		if pe != nil {
			e = pe
			break
		}
		if i+1 < limit {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if errors.Is(e, finished) {
		fmt.Println("session ended")
		if e == spokenExit {
			return a.playFarewell()
		}
		return a.tone(390)
	}
	return e
}
