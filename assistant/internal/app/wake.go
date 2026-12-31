package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

const wakeLog = "/userdata/user.log"
const marker = "OrionCore onKeyWordDetected "

type wakeReader struct {
	path   string
	info   os.FileInfo
	offset int64
	suffix []byte
}

func (w *wakeReader) reset() error {
	info, e := os.Stat(w.path)
	if e != nil {
		return e
	}
	w.info = info
	w.offset = info.Size()
	w.suffix = nil
	return nil
}

func (w *wakeReader) poll() (bool, error) {
	info, e := os.Stat(w.path)
	if e != nil {
		return false, e
	}
	if w.info == nil || !os.SameFile(w.info, info) || info.Size() < w.offset {
		w.info = info
		w.offset = 0
		w.suffix = nil
	}
	if info.Size() == w.offset {
		return false, nil
	}
	f, e := os.Open(w.path)
	if e != nil {
		return false, e
	}
	defer f.Close()
	if info.Size()-w.offset > 131072 {
		w.offset = info.Size() - 131072
		w.suffix = nil
	}
	buf := make([]byte, info.Size()-w.offset)
	n, e := f.ReadAt(buf, w.offset)
	if e != nil && e != io.EOF {
		return false, e
	}
	w.offset += int64(n)
	data := append(w.suffix, buf[:n]...)
	w.suffix = nil
	if bytes.Contains(data, []byte(marker)) {
		return true, nil
	}
	for k := min(len(data), len(marker)-1); k > 0; k-- {
		if bytes.HasSuffix(data, []byte(marker[:k])) {
			w.suffix = []byte(marker[:k])
			break
		}
	}
	return false, nil
}

func (a *App) listen(test bool) error {
	w := wakeReader{path: a.cfg.WakeLog}
	if e := w.reset(); e != nil {
		return e
	}
	fmt.Println("READY voice")
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.Now().Add(14 * time.Second)
	for {
		select {
		case <-a.ctx.Done():
			return a.ctx.Err()
		case <-ticker.C:
		}
		if test && time.Now().After(deadline) {
			return errors.New("wake timeout")
		}
		ok, e := w.poll()
		if e != nil || !ok {
			continue
		}
		fmt.Println("voice wake")
		if test {
			_, e := a.record(2)
			if e != nil && !errors.Is(e, finished) {
				return e
			}
			fmt.Println("WAKE_OK", owner())
			return nil
		}
		if e := a.turn(12); e != nil {
			fmt.Println(e)
			a.tone(260)
		}
		time.Sleep(450 * time.Millisecond)
		for w.reset() != nil {
			if a.ctx.Err() != nil {
				return a.ctx.Err()
			}
			time.Sleep(time.Second)
		}
		fmt.Println("READY voice")
	}
}
