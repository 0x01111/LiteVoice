package app

import (
	"context"
	"errors"
	"strings"
	"sync"

	"xiaoya/internal/llm"
	"xiaoya/internal/nas"
	"xiaoya/internal/panel"
)

// streamChatAndSpeak runs the 3-stage pipeline:
// Stage 1 (DeepSeek SSE) -> llm.Splitter -> Stage 2 (2 concurrent TTS workers, ordered) -> Stage 3 (playChunk).
func (a *App) streamChatAndSpeak(question string, request map[string]any, playChunk func([]byte) error) (fullText, toolName string, err error) {
	return a.streamWithVoice(preferStella("", question, false), request, playChunk, nil, a.prefs.Current())
}

func (a *App) streamWithVoice(stella bool, request map[string]any, playChunk func([]byte) error, d *nas.Dialog, cfg panel.Settings) (fullText, toolName string, err error) {
	streamCtx, cancel := context.WithCancel(a.ctx)
	defer cancel()

	type pcmItem struct {
		source string
		pcm    []byte
		err    error
	}
	type ttsJob struct {
		text string
		done chan pcmItem
	}

	jobsCh := make(chan ttsJob, 4)
	textCh := make(chan string, 256)
	orderCh := make(chan chan pcmItem, 3)

	var chatErr error
	var wg sync.WaitGroup

	// Stage 1: Stream LLM deltas and enqueue ordered TTS jobs.
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobsCh)
		defer close(orderCh)
		sendPart := func(part string) {
			done := make(chan pcmItem, 1)
			job := ttsJob{text: part, done: done}
			select {
			case orderCh <- done:
			case <-streamCtx.Done():
				return
			}
			select {
			case jobsCh <- job:
			case <-streamCtx.Done():
				done <- pcmItem{err: streamCtx.Err()}
			}
		}
		for part := range textCh {
			if streamCtx.Err() != nil {
				return
			}
			sendPart(part)
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(textCh)
		var sp llm.Splitter
		sendPart := func(part string) {
			select {
			case textCh <- part:
			case <-streamCtx.Done():
			}
		}
		fullText, toolName, chatErr = a.chatClient().Stream(streamCtx, request, func(delta string) {
			for _, part := range sp.Push(delta) {
				sendPart(part)
			}
		})
		if chatErr == nil && toolName == "" {
			for _, part := range sp.Flush() {
				sendPart(part)
			}
		}
	}()

	// NAS serializes inference. Prefetch during playback without queuing competing requests.
	ttsWorkers := 2
	if !cfg.Cloud(stella) {
		ttsWorkers = 1
	}
	for w := 0; w < ttsWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobsCh {
				if streamCtx.Err() != nil {
					job.done <- pcmItem{err: streamCtx.Err()}
					continue
				}
				pcm, source, se := a.selectedVoice(streamCtx, "", job.text, a.speechDir, stella, cfg)
				job.done <- pcmItem{pcm: pcm, source: source, err: se}
			}
		}()
	}

	// Stage 3: Await synthesized chunks strictly in sentence order and stream to playChunk.
	var playErr error
	played := false
	for doneCh := range orderCh {
		item := <-doneCh
		if playErr != nil {
			continue
		}
		if item.err != nil {
			playErr = item.err
			cancel()
			continue
		}
		if len(item.pcm) == 0 {
			continue
		}
		if pe := playChunk(item.pcm); pe != nil {
			playErr = pe
			cancel()
			continue
		}
		d.Mark(item.source)
		played = true
	}

	wg.Wait()

	if playErr != nil {
		return fullText, toolName, playErr
	}
	if chatErr != nil {
		return fullText, toolName, chatErr
	}
	if toolName != "" {
		return "", toolName, nil
	}
	if strings.TrimSpace(fullText) == "" || !played {
		return "", "", errors.New("no answer")
	}
	return fullText, "", nil
}
