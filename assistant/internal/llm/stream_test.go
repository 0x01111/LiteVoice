package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStreamResponseFormats(t *testing.T) {
	for _, tc := range []struct{ format, body string }{
		{"application/json", `{"choices":[{"message":{"content":"你好"}}]}`},
		{"text/event-stream", "data: " + `{"choices":[{"delta":{"content":"你"}}]}` + "\n\ndata: " + `{"choices":[{"delta":{"content":"好"}}]}` + "\n\ndata: [DONE]\n\n"},
	} {
		t.Run(tc.format, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req map[string]any
				if r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || req["stream"] != true {
					t.Error("invalid streaming request")
				}
				w.Header().Set("Content-Type", tc.format)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			req := map[string]any{"stream": false}
			var got string
			text, tool, err := (Client{Base: srv.URL}).Stream(context.Background(), req, func(s string) { got += s })
			if err != nil || tool != "" || got != "你好" || text != got || req["stream"] != false {
				t.Fatalf("text=%q deltas=%q tool=%q err=%v request=%v", text, got, tool, err, req)
			}
		})
	}
}
