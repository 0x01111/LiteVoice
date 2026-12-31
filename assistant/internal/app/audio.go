package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"

	"xiaoya/internal/audio"
)

func (a *App) play(b []byte) error {
	t, c := context.WithTimeout(a.ctx, 115*time.Second)
	defer c()
	cmd := exec.CommandContext(t, "aplay", "-q", "-D", "default", "-t", "raw", "-f", "S16_LE", "-c", "1", "-r", "24000")
	cmd.Stdin = bytes.NewReader(b)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (a *App) tone(hz float64) error {
	b := make([]byte, 7200)
	for i := 0; i < len(b)/2; i++ {
		le.PutUint16(b[i*2:], uint16(int16(5000*math.Sin(2*math.Pi*hz*float64(i)/24000)*math.Sin(math.Pi*float64(i)/3600))))
	}
	return a.play(b)
}

// Keep channel 6 only. Trim silence in 20 ms windows and normalize quiet speech.
func mono(raw []byte) ([]byte, error) {
	var p []byte
	start, end, peak, active := -1, 0, 0, 0
	for pos := 0; pos+5120 <= len(raw); pos += 5120 {
		energy := 0
		for i := pos + 10; i < pos+5120; i += 16 {
			x := int(int16(le.Uint16(raw[i:])))
			energy += x * x
			peak = max(peak, x, -x)
			p = append(p, raw[i:i+2]...)
		}
		if energy > 320*18*18 {
			if start < 0 {
				start = max(0, len(p)-12800)
			}
			end = len(p)
			active++
		}
	}
	if active < 6 {
		return nil, finished
	}
	p = p[start:min(len(p), end+12800)]
	gain := min(24, 26000/peak)
	if gain > 1 {
		for i := 0; i < len(p); i += 2 {
			le.PutUint16(p[i:], uint16(int(int16(le.Uint16(p[i:])))*gain))
		}
	}
	return p, nil
}

func shell(s string) string {
	b, _ := exec.Command("sh", "-c", s).Output()
	return strings.TrimSpace(string(b))
}

const status = "/proc/asound/card0/pcm0c/sub0/status"

func owner() bool {
	return shell(`p=$(pidof OrionOSClient); test -n "$p" && grep -q "owner_pid *: $p$" `+status+` && grep -q RUNNING `+status+` && echo yes`) == "yes"
}

func waitOwner() bool {
	for i := 0; i < 24; i++ {
		if owner() {
			return true
		}
		time.Sleep(250 * time.Millisecond)
	}
	return false
}

func (a *App) record(seconds int) ([]byte, error)       { return a.captureDevice(seconds, false) }
func (a *App) recordVAD(maxSeconds int) ([]byte, error) { return a.captureDevice(maxSeconds, true) }

func (a *App) captureDevice(seconds int, useVAD bool) (p []byte, err error) {
	a.audioLock.Lock()
	defer a.audioLock.Unlock()
	var w, pid string
	for attempt := 0; attempt < 24; attempt++ {
		w = shell("pidof watch_orion_service.sh")
		pid = shell("pidof OrionOSClient")
		if w != "" && pid != "" && strings.Trim(w+pid, "0123456789") == "" && owner() {
			break
		}
		if attempt == 23 {
			return nil, errors.New("factory client unavailable")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if shell("readlink /proc/"+pid+"/exe") != "/oem/OrionOSClient" {
		return nil, errors.New("wrong client")
	}
	guardSec := max(14, seconds+6)
	// Recovery runs independently even if this process exits during capture.
	guard := fmt.Sprintf("/tmp/xya-guard-%d-%d", os.Getpid(), time.Now().UnixNano())
	if shell(fmt.Sprintf("touch %s || exit 1; nohup sh -c 'sleep %d; if test -f %s; then kill -CONT %s; rm -f %s; fi' </dev/null >/dev/null 2>&1 & echo ready", guard, guardSec, guard, w, guard)) != "ready" {
		return nil, errors.New("no recovery")
	}
	defer func() {
		shell("kill -CONT " + w + " && rm -f " + guard)
		// For interactive VAD mode, let OrionOSClient restart in parallel with ASR/LLM instead of blocking 2s!
		if useVAD {
			return
		}
		if !waitOwner() {
			err = errors.New("check factory recovery")
		}
	}()
	if shell("kill -STOP "+w+" && kill -KILL "+pid+" && echo ok") != "ok" {
		return nil, errors.New("mic busy")
	}
	time.Sleep(300 * time.Millisecond)
	if err = a.tone(880); err != nil {
		return
	}
	t, c := context.WithTimeout(a.ctx, time.Duration(seconds+3)*time.Second)
	defer c()
	cmd := exec.CommandContext(t, "arecord", "-q", "--fatal-errors", "-N", "-D", "hw:0,0", "-t", "raw", "-f", "S16_LE", "-c", "8", "-r", "16000", "--period-size=1024", "--buffer-size=16384", "-d", fmt.Sprint(seconds))
	if !useVAD {
		raw, e := cmd.Output()
		if e != nil || len(raw) != seconds*256000 {
			return nil, errors.New("capture failed")
		}
		a.tone(540)
		return mono(raw)
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return nil, errors.New("capture pipe failed")
	}
	if e := cmd.Start(); e != nil {
		return nil, errors.New("capture start failed")
	}
	t0 := time.Now()
	p, vadErr := audio.CaptureVAD(stdout, seconds)
	c()
	_ = cmd.Wait()
	if vadErr != nil {
		if errors.Is(vadErr, audio.ErrNoSpeech) {
			return nil, finished
		}
		return nil, vadErr
	}
	fmt.Printf("VAD captured %.2fs audio in %.2fs\n", float64(len(p))/32000.0, time.Since(t0).Seconds())
	a.tone(540)
	return p, nil
}
