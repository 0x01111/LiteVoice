package panel

import (
	"encoding/json"
	"errors"
	"os"
	"sync"
	"sync/atomic"

	"xiaoya/internal/audio"
)

type Settings struct {
	Model    string
	Style    string
	Mode     string
	Engine   string
	Speaker  int
	Fallback bool
	Speed    int
	Boost    int
	Legacy   string `json:"-"`
}

// Store holds Settings for one application. Set LocalURL before serving requests.
type Store struct {
	LocalURL string
	active   atomic.Pointer[Settings]
	mu       sync.Mutex
}

func NewStore(initial Settings) *Store {
	p := new(Store)
	p.active.Store(&initial)
	return p
}

func (s Settings) StylePrompt() string { return styles[s.Style] }

var styles = map[string]string{"normal": "", "short": " 回答尽量简明，直接说重点。", "kind": " 用温柔、亲切的语气和自然的短句回答。", "fun": " 语气活泼，适当加入有趣的比喻，方便听懂。"}

func (p *Store) Current() Settings {
	if s := p.active.Load(); s != nil {
		return *s
	}
	v := Settings{Model: "deepseek-flash", Style: "normal", Mode: "hybrid", Engine: "matcha", Fallback: true, Speed: 100, Legacy: p.LocalURL}
	if p.LocalURL == "" {
		v.Mode = "cloud"
	}
	return v
}

func (s Settings) Valid() bool {
	_, ok := styles[s.Style]
	if !ok || (s.Model != "deepseek-flash" && s.Model != "deepseek-v4-pro") || (s.Mode != "cloud" && s.Mode != "hybrid" && s.Mode != "nas") || s.Engine != "matcha" || s.Speed < 90 || s.Speed > 110 {
		return false
	}
	return s.Speaker == 0 && s.Boost >= -1 && s.Boost <= 1
}

func (s Settings) Endpoint(fallback string) string {
	if s.Legacy != "" {
		return s.Legacy
	}
	return fallback
}

func (s Settings) Cloud(special bool) bool { return s.Mode == "cloud" || s.Mode == "hybrid" && special }

func (s Settings) Adjust(p []byte) []byte {
	p = audio.Enhance(p, s.Boost)
	if s.Speed == 100 || len(p) < 4 {
		return p
	}
	return audio.Resample(p, s.Speed, 100)
}

func (p *Store) saveSettings(path string, v Settings) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !v.Valid() {
		return errors.New("invalid settings")
	}
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".part", data, 0600); e != nil {
		return e
	}
	if e = os.Rename(path+".part", path); e != nil {
		return e
	}
	p.active.Store(&v)
	return nil
}

func (p *Store) Load() {
	var v Settings
	if b, e := os.ReadFile("settings.json"); e == nil && json.Unmarshal(b, &v) == nil && v.Valid() {
		p.active.Store(&v)
	}
}
