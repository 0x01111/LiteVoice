package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	vadFrame8chBytes = 5120 // 20 ms @ 16 kHz, 8 ch, S16_LE
	vadFrameMono     = 640  // 20 ms @ 16 kHz, 1 ch, S16_LE (320 samples)
	vadWarmupFrames  = 12   // 240 ms skipped after tone(880) & HPF startup settling
	vadCalibFrames   = 10   // 200 ms ambient noise calibration (post-warmup)
	vadPreRollFrames = 15   // 300 ms pre-speech buffer
	vadWaitFrames    = 275  // 5.5 s wait for user to start speaking
	vadStartHold     = 3    // 60 ms consecutive active frames to trigger onset
	vadMinRealActive = 7    // 140 ms voiced frames required to count as real speech (vs tap)
	vadEndSilence    = 42   // 840 ms silence after real speech -> stop recording
	vadTrailKeep     = 10   // 200 ms trailing padding kept after last speech frame
)

// hpf220 is a 2nd-order Butterworth high-pass filter (fc = 220 Hz @ fs = 16000 Hz).
// Hardware measurement on Xiaoya Nano hw:0,0 ch6 showed ~25-33 RMS of 50-53 Hz mains hum
// in silence vs ~1.6 RMS in the >220 Hz speech band (-24 dB noise floor reduction).
type hpf220 struct {
	x1, x2 float64
	y1, y2 float64
}

func (f *hpf220) filterFrame(raw []byte) (monoFrame []byte, rms float64, peak int) {
	const (
		b0 = 0.94073735
		b1 = -1.88147469
		b2 = 0.94073735
		a1 = -1.87795954
		a2 = 0.88498984
	)
	n := (len(raw) - 10 + 15) / 16
	if n <= 0 {
		return nil, 0, 0
	}
	monoFrame = make([]byte, n*2)
	var sumSq float64
	idx := 0
	for i := 10; i+1 < len(raw); i += 16 {
		s := float64(int16(le.Uint16(raw[i:])))
		out := b0*s + b1*f.x1 + b2*f.x2 - a1*f.y1 - a2*f.y2
		f.x2, f.x1 = f.x1, s
		f.y2, f.y1 = f.y1, out

		v := int(math.Round(out))
		if v > 32767 {
			v = 32767
		} else if v < -32768 {
			v = -32768
		}
		if v > peak {
			peak = v
		} else if -v > peak {
			peak = -v
		}
		sumSq += out * out
		le.PutUint16(monoFrame[idx*2:], uint16(int16(v)))
		idx++
	}
	rms = math.Sqrt(sumSq / float64(n))
	return monoFrame, rms, peak
}

// captureVAD reads 20ms 8-channel PCM frames from r and stops automatically after
// the user finishes speaking (840ms silence) or after ~5.5s of initial silence.
func captureVAD(r io.Reader, maxSeconds int) ([]byte, error) {
	if maxSeconds <= 0 {
		maxSeconds = 14
	}
	maxFrames := maxSeconds * 50
	buf := make([]byte, vadFrame8chBytes)

	var hpf hpf220
	var preRoll [][]byte
	var calibRMS []float64
	noiseFloor := 2.0
	thresh := 7.0
	calibrated := false
	maxRMS := 0.0

	started := false
	consecActive := 0
	silentFrames := 0
	activeCount := 0
	lastActiveIdx := 0
	peak := 0
	waitFrames := 0

	var frames [][]byte

	for frameIdx := 0; frameIdx < maxFrames; frameIdx++ {
		_, err := io.ReadFull(r, buf)
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return nil, err
		}
		// Always step the HPF even during warmup so filter state settles cleanly.
		mf, rms, fp := hpf.filterFrame(buf)
		if frameIdx < vadWarmupFrames {
			continue
		}
		if rms > maxRMS {
			maxRMS = rms
		}

		if !calibrated {
			calibRMS = append(calibRMS, rms)
			if len(calibRMS) >= vadCalibFrames {
				sorted := append([]float64(nil), calibRMS...)
				sort.Float64s(sorted)
				noiseFloor = sorted[len(sorted)/3]
				thresh = max(6.5, min(45.0, noiseFloor*3.0+2.5))
				calibrated = true
			}
		}

		curThresh := thresh
		if !calibrated {
			curThresh = 14.0
		}
		isSpeech := rms > curThresh

		if !started {
			preRoll = append(preRoll, mf)
			if len(preRoll) > vadPreRollFrames {
				preRoll = preRoll[1:]
			}
			if isSpeech {
				consecActive++
				if consecActive >= vadStartHold {
					started = true
					for _, pf := range preRoll {
						frames = append(frames, pf)
						for i := 0; i < len(pf); i += 2 {
							v := int(int16(le.Uint16(pf[i:])))
							if v > peak {
								peak = v
							} else if -v > peak {
								peak = -v
							}
						}
					}
					activeCount = consecActive
					lastActiveIdx = len(frames)
					silentFrames = 0
					preRoll = nil
				}
			} else {
				consecActive = 0
				waitFrames++
				if waitFrames >= vadWaitFrames {
					fmt.Printf("VAD silent exit (noise=%.1f thresh=%.1f max_rms=%.1f)\n", noiseFloor, thresh, maxRMS)
					return nil, finished
				}
			}
			continue
		}

		frames = append(frames, mf)
		if fp > peak {
			peak = fp
		}
		if isSpeech {
			activeCount++
			lastActiveIdx = len(frames)
			silentFrames = 0
		} else {
			silentFrames++
			if silentFrames >= vadEndSilence {
				if activeCount >= vadMinRealActive {
					break
				}
				waitFrames += len(frames)
				if waitFrames >= vadWaitFrames {
					fmt.Printf("VAD short-blip exit (noise=%.1f thresh=%.1f max_rms=%.1f)\n", noiseFloor, thresh, maxRMS)
					return nil, finished
				}
				started = false
				consecActive = 0
				silentFrames = 0
				activeCount = 0
				lastActiveIdx = 0
				peak = 0
				frames = nil
			}
		}
	}

	if !started || activeCount < vadMinRealActive || peak == 0 {
		fmt.Printf("VAD no-speech exit (noise=%.1f thresh=%.1f max_rms=%.1f active=%d)\n", noiseFloor, thresh, maxRMS, activeCount)
		return nil, finished
	}

	keepEnd := min(len(frames), lastActiveIdx+vadTrailKeep)
	frames = frames[:keepEnd]

	out := make([]byte, 0, len(frames)*vadFrameMono)
	for _, f := range frames {
		out = append(out, f...)
	}

	gain := min(24, 26000/peak)
	if gain > 1 {
		for i := 0; i < len(out); i += 2 {
			v := int(int16(le.Uint16(out[i:]))) * gain
			if v > 32767 {
				v = 32767
			} else if v < -32768 {
				v = -32768
			}
			le.PutUint16(out[i:], uint16(int16(v)))
		}
	}
	return out, nil
}

// sentenceSplitter accumulates LLM text deltas and flushes speakable clauses/sentences.
type sentenceSplitter struct {
	buf  []rune
	sent int
}

func isStrongEnd(r rune) bool {
	return strings.ContainsRune("。！？!?\n；;", r)
}

func isPeriodEnd(runes []rune, idx int) bool {
	if runes[idx] != '.' {
		return false
	}
	// Do not split decimal numbers like 3.14 or version numbers like 1.5.
	if idx > 0 && idx+1 < len(runes) && unicode.IsDigit(runes[idx-1]) && unicode.IsDigit(runes[idx+1]) {
		return false
	}
	return true
}

func isClausePause(runes []rune, idx int) bool {
	r := runes[idx]
	if r == ':' || r == '：' {
		if idx > 0 && idx+1 < len(runes) && unicode.IsDigit(runes[idx-1]) && unicode.IsDigit(runes[idx+1]) {
			return false
		}
		return true
	}
	return r == '，' || r == ','
}

func hasSpeakableContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func (sp *sentenceSplitter) Push(delta string) []string {
	if delta == "" {
		return nil
	}
	sp.buf = append(sp.buf, []rune(delta)...)
	var out []string

	for {
		minLen := 22
		maxLen := 65
		allowClause := false
		if sp.sent == 0 {
			minLen = 12
			maxLen = 38
			allowClause = true
		}

		cut := -1
		for i := 0; i < min(len(sp.buf), maxLen); i++ {
			if isStrongEnd(sp.buf[i]) || isPeriodEnd(sp.buf, i) {
				if i+1 >= minLen {
					cut = i + 1
					break
				}
			}
			if allowClause && i+1 >= 14 && isClausePause(sp.buf, i) {
				cut = i + 1
				break
			}
		}

		if cut < 0 && len(sp.buf) >= maxLen {
			for i := maxLen; i > maxLen/2; i-- {
				if isClausePause(sp.buf, i-1) || unicode.IsSpace(sp.buf[i-1]) {
					cut = i
					break
				}
			}
			if cut < 0 {
				cut = maxLen
			}
		}

		if cut < 0 {
			break
		}

		part := strings.TrimSpace(string(sp.buf[:cut]))
		sp.buf = sp.buf[cut:]
		if hasSpeakableContent(part) {
			out = append(out, part)
			sp.sent++
		}
	}
	return out
}

func (sp *sentenceSplitter) Flush() []string {
	if len(sp.buf) == 0 {
		return nil
	}
	part := strings.TrimSpace(string(sp.buf))
	sp.buf = nil
	if !hasSpeakableContent(part) {
		return nil
	}
	sp.sent++
	return []string{part}
}

var streamHTTPClient = &http.Client{
	Timeout:       75 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// chatStream calls /chat/completions with stream=true and emits text deltas via onDelta.
// It also seamlessly handles plain non-streaming JSON responses (for tests and fallbacks).
func (a api) chatStream(c context.Context, request map[string]any, onDelta func(string)) (fullText, toolName string, err error) {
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
	r, err := http.NewRequestWithContext(c, "POST", a.base+chat, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	r.Header.Set("Authorization", "Bearer "+a.key)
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

// pcmStream keeps a single aplay process open across streamed sentence chunks for gapless audio.
type pcmStream struct {
	mu      sync.Mutex
	locked  bool
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	cancel  context.CancelFunc
	started bool
}

func (p *pcmStream) WriteChunk(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		audioLock.Lock()
		p.locked = true
		t, cancel := context.WithCancel(ctx)
		cmd := exec.CommandContext(t, "aplay", "-q", "-D", "default", "-t", "raw", "-f", "S16_LE", "-c", "1", "-r", "24000")
		cmd.Stderr = os.Stderr
		stdin, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			audioLock.Unlock()
			p.locked = false
			return err
		}
		if err := cmd.Start(); err != nil {
			stdin.Close()
			cancel()
			audioLock.Unlock()
			p.locked = false
			return err
		}
		p.cmd = cmd
		p.stdin = stdin
		p.cancel = cancel
		p.started = true
	}
	// Limit each write by its own playback duration, not the total reply length.
	timer := time.AfterFunc(time.Duration(len(b)/48000+15)*time.Second, p.cancel)
	defer timer.Stop()
	_, err := p.stdin.Write(b)
	return err
}

func (p *pcmStream) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		return nil
	}
	timer := time.AfterFunc(12*time.Second, p.cancel)
	defer timer.Stop()
	closeErr := p.stdin.Close()
	waitErr := p.cmd.Wait()
	p.cancel()
	p.started = false
	if p.locked {
		audioLock.Unlock()
		p.locked = false
	}
	if closeErr != nil {
		return closeErr
	}
	return waitErr
}

// streamChatAndSpeak runs the 3-stage pipeline:
// Stage 1 (DeepSeek SSE) -> sentenceSplitter -> Stage 2 (2 concurrent TTS workers, ordered) -> Stage 3 (playChunk).
func (a api) streamChatAndSpeak(question string, request map[string]any, playChunk func([]byte) error) (fullText, toolName string, err error) {
	return a.streamWithVoice(preferStella("", question, false), request, playChunk, nil, currentSettings())
}
func (a api) turnSpeech(text string, stella bool) ([]byte, error) {
	if stella {
		return a.stellaSpeech(text, speechDir)
	}
	return a.synthesize(text)
}
func (a api) streamWithVoice(stella bool, request map[string]any, playChunk func([]byte) error, d *dialog, cfg settings) (fullText, toolName string, err error) {
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type pcmItem struct {
		source string
		pcm    []byte
		err    error
	}
	type ttsJob struct {
		idx  int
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
		idx := 0
		sendPart := func(part string) {
			done := make(chan pcmItem, 1)
			job := ttsJob{idx: idx, text: part, done: done}
			idx++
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
		var sp sentenceSplitter
		sendPart := func(part string) {
			select {
			case textCh <- part:
			case <-streamCtx.Done():
			}
		}
		fullText, toolName, chatErr = a.chatStream(streamCtx, request, func(delta string) {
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
	if !cfg.cloud(stella) {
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
				pcm, source, se := a.selectedVoice("", job.text, speechDir, stella, cfg)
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
		d.mark(item.source)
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
