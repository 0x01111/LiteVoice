package audio

import (
	"bytes"
	"errors"
	"math"
	"testing"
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
	_, err := CaptureVAD(r, 14)
	if !errors.Is(err, ErrNoSpeech) {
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
	pcm, err := CaptureVAD(r, 14)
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
	pcm, err := CaptureVAD(r, 14)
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
	pcm, err := CaptureVAD(r, 14)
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
	pcm, err := CaptureVAD(r, 14)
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
