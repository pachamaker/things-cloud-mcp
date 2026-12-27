//go:build glama || (e2e && fakecloud)

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

const (
	fakeHistoryKey = "fake-history-key"
	fakePageSize   = 40
)

type syntheticHistory struct {
	mu    sync.Mutex
	slots []map[string]json.RawMessage
}

func (f *syntheticHistory) respond(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	history := "/version/1/history/" + fakeHistoryKey
	q := req.URL.Query()
	switch path := req.URL.Path; {
	case req.Method == http.MethodGet && strings.HasPrefix(path, "/version/1/account/"):
		return fakeJSON(req, http.StatusOK, map[string]any{
			"email": strings.TrimPrefix(path, "/version/1/account/"), "history-key": fakeHistoryKey,
			"status": "SYAccountStatusActive", "SLA-version-accepted": "1", "issues": []any{}, "maildrop-email": "",
		})
	case req.Method == http.MethodGet && path == history:
		return fakeJSON(req, http.StatusOK, map[string]any{
			"latest-server-index": len(f.slots), "latest-schema-version": 301,
			"is-empty": len(f.slots) == 0, "latest-total-content-size": 0,
		})
	case req.Method == http.MethodGet && path == history+"/items":
		start, err := strconv.Atoi(q.Get("start-index"))
		if err != nil || start < 0 || start > len(f.slots) {
			return fakeJSON(req, http.StatusInternalServerError, map[string]any{"error": "start-index"})
		}
		end := min(start+fakePageSize, len(f.slots))
		return fakeJSON(req, http.StatusOK, map[string]any{
			"items": f.slots[start:end], "current-item-index": len(f.slots), "schema": 301,
			"latest-total-content-size": 0, "start-total-content-size": 0, "end-total-content-size": 0,
		})
	case req.Method == http.MethodPost && path == history+"/commit":
		ancestor, err := strconv.Atoi(q.Get("ancestor-index"))
		if err != nil || ancestor != len(f.slots) {
			return fakeJSON(req, http.StatusConflict, map[string]any{"error": "OutdatedAncestor"})
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		var slot map[string]json.RawMessage
		if err := json.Unmarshal(body, &slot); err != nil {
			return fakeJSON(req, http.StatusBadRequest, map[string]any{"error": "body"})
		}
		f.slots = append(f.slots, slot)
		return fakeJSON(req, http.StatusOK, map[string]any{"server-head-index": len(f.slots)})
	}
	return fakeJSON(req, http.StatusNotFound, map[string]any{"error": "not found"})
}

func fakeJSON(req *http.Request, status int, v any) (*http.Response, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(b)),
		ContentLength: int64(len(b)), Request: req,
	}, nil
}
