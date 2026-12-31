package audio

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

func NewPlayer(ctx context.Context, lock sync.Locker) *Player { return &Player{ctx: ctx, lock: lock} }

// Player keeps a single aplay process open across streamed sentence chunks for gapless audio.
type Player struct {
	ctx  context.Context
	lock sync.Locker
	mu   sync.Mutex

	cmd     *exec.Cmd
	stdin   io.WriteCloser
	cancel  context.CancelFunc
	started bool
}

func (p *Player) WriteChunk(b []byte) error {
	if len(b) == 0 {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		p.lock.Lock()

		t, cancel := context.WithCancel(p.ctx)
		cmd := exec.CommandContext(t, "aplay", "-q", "-D", "default", "-t", "raw", "-f", "S16_LE", "-c", "1", "-r", "24000")
		cmd.Stderr = os.Stderr
		stdin, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			p.lock.Unlock()

			return err
		}
		if err := cmd.Start(); err != nil {
			stdin.Close()
			cancel()
			p.lock.Unlock()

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

func (p *Player) Close() error {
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
	p.lock.Unlock()
	if closeErr != nil {
		return closeErr
	}
	return waitErr
}
