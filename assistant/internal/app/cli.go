package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"strings"

	"xiaoya/internal/conversation"
	"xiaoya/internal/nas"
	"xiaoya/internal/speech"
)

// Run dispatches a single command for this process.
func Run(parent context.Context) error {
	debug.SetMemoryLimit(18 << 20)
	if len(os.Args) != 2 {
		return errors.New("expected check, probe, listen or once")
	}
	a := newApp(parent, defaultConfig())
	action := os.Args[1]
	if handled, err := a.runLocalCommand(action); handled {
		return err
	}
	if err := a.initCloudAPI(); err != nil {
		return err
	}
	switch action {
	case "listen":
		return a.runListen()
	case "once":
		return a.runOnce()
	}
	if handled, err := a.runAPICommand(action); handled {
		return err
	}
	return errors.New("unknown action")
}

func (a *App) initCloudAPI() error {
	data, e := os.ReadFile(a.cfg.KeyFile)
	if e != nil {
		return e
	}
	key := strings.TrimSpace(string(data))
	if !strings.HasPrefix(key, "sk-") {
		return errors.New("invalid key")
	}
	r, _ := http.NewRequestWithContext(a.ctx, "GET", a.cfg.APIBase+"/models", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	resp, e := a.http.Do(r)
	if e != nil {
		return e
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("key check HTTP %d", resp.StatusCode)
	}
	a.api.key = key
	a.prefs.LocalURL = speech.LoadURL(a.cfg.TTSURLFile)
	if a.prefs.LocalURL != "" {
		fmt.Println("TTS hybrid enabled")
	}
	return nil
}

func (a *App) openNAS() *nas.Client {
	return nas.Open(
		speech.LoadURL(a.cfg.HistoryURLFile),
		a.cfg.NASCertFile,
		a.cfg.NASKeyFile,
		a.cfg.HistoryOutboxDir,
	)
}

func (a *App) runListen() error {
	a.prefs.Load()
	a.tools = a.makeTools()
	a.prefs.Start(a.ctx, a.speechClient(), a.tools.masterLevel)
	if c := a.openNAS(); c != nil {
		a.nas = c
		go a.nas.Send(a.ctx)
		fmt.Println("NAS history enabled")
	}
	a.speechDir = a.cfg.SpeechCacheDir
	go a.runScheduler()
	a.memories = conversation.NewStore(a.cfg.MemoryFile)
	a.roles = conversation.NewRoles(a.cfg.RoleFile, deviceNow)
	fmt.Println("memory enabled")
	fmt.Println("role active", a.roles.Current().Name)
	return a.listen(false)
}

func (a *App) runOnce() error {
	a.tools = a.makeTools()
	a.memories = conversation.NewStore(a.cfg.MemoryFile)
	a.roles = conversation.NewRoles(a.cfg.RoleFile, deviceNow)
	return a.turn(1)
}
