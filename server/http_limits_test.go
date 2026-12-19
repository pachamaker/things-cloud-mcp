package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKI41RequestLimit(t *testing.T) {
	for _, size := range []int{1 << 20, 1<<20 + 1} {
		for _, chunked := range []bool{false, true} {
			body := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
			req := httptest.NewRequest(http.MethodPost, "http://localhost/mcp", strings.NewReader(body+strings.Repeat(" ", size-len(body))))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if chunked {
				req.ContentLength = -1
				req.TransferEncoding = []string{"chunked"}
			}
			w := httptest.NewRecorder()
			newRouter(localGate{}, false).ServeHTTP(w, req)
			want := 200
			if size > 1<<20 {
				want = 413
			}
			if w.Code != want {
				t.Errorf("size %d chunked %t: got %d want %d", size, chunked, w.Code, want)
			}
		}
	}
}
