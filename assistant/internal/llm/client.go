package llm

import (
	"net/http"
	"time"
)

// Client sends requests to the configured chat service.
type Client struct{ Base, Key string }

const chat = "/chat/completions"

var streamHTTPClient = &http.Client{
	Timeout:       75 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}
