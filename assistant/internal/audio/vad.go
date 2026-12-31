package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

var le = binary.LittleEndian

// ErrNoSpeech is returned by CaptureVAD when no speech is detected.
var ErrNoSpeech = errors.New("no speech")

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

// CaptureVAD reads 20ms 8-channel PCM frames from r and stops automatically after
// the user finishes speaking (840ms silence) or after ~5.5s of initial silence.
func CaptureVAD(r io.Reader, maxSeconds int) ([]byte, error) {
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
					return nil, ErrNoSpeech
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
					return nil, ErrNoSpeech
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
		return nil, ErrNoSpeech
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
