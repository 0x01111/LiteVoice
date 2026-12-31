package speech

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCanceledLocalRequestSkipsFallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	c := Client{Post: func(context.Context, []byte) ([]byte, error) { t.Fatal("unexpected cloud request"); return nil, nil }}
	_, _, err := c.Synthesize(ctx, "", "你好", "", Options{Engine: "piper", Endpoint: srv.URL, Mode: "hybrid", Fallback: true})
	if !errors.Is(err, context.Canceled) || !piperReady(srv.URL) {
		t.Fatalf("cancellation marked NAS unhealthy or returned wrong error: %v", err)
	}
}

func TestCanceledCloudRequestSkipsRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	c := Client{Post: func(c context.Context, _ []byte) ([]byte, error) { calls++; cancel(); return nil, c.Err() }}
	_, err := c.Cloud(ctx, "你好")
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}
