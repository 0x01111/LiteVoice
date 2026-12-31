package app

import (
	"context"
	"net/http"
	"sync"
	"time"

	"xiaoya/internal/conversation"
	"xiaoya/internal/nas"
	"xiaoya/internal/panel"
)

// App owns all runtime dependencies and mutable state for one assistant instance.
type App struct {
	ctx       context.Context
	cfg       Config
	http      *http.Client
	api       api
	prefs     *panel.Store
	speechDir string
	memories  *conversation.Store
	roles     *conversation.RoleManager
	tools     *toolbox
	nas       *nas.Client
	audioLock sync.Mutex
}

func newApp(parent context.Context, cfg Config) *App {
	if parent == nil {
		parent = context.Background()
	}
	hc := &http.Client{
		Timeout:       35 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &App{
		ctx:   parent,
		cfg:   cfg,
		http:  hc,
		api:   api{base: cfg.APIBase, http: hc},
		prefs: new(panel.Store),
	}
}
