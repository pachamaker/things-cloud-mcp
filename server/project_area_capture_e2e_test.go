//go:build e2e

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureProjectAreaMove(t *testing.T) {
	h := startSandboxHarness(t, harnessReadOnly)
	items, _, err := h.observer.itemsSince(0)
	if err != nil {
		t.Fatalf("read sandbox history: %s", h.red.redact(err.Error()))
	}
	if posts := h.cloud.stats().CommitPosts; posts != 0 {
		t.Fatalf("read-only capture attempted %d commits", posts)
	}
	fx, err := buildProjectAreaCapture(items)
	if err != nil {
		t.Fatal(err)
	}
	fx.Source = "read-only sandbox project Area move; record native client version and provenance separately"
	fx.CapturedOn = h.today.String()
	fx.HistoryHead = h.startIndex
	var buf bytes.Buffer
	if err := encodeCaptureJSON(&buf, fx, "  "); err != nil {
		t.Fatal(err)
	}
	if data := buf.String(); h.red.redact(data) != data || strings.Contains(data, "@") {
		t.Fatal("capture failed secret redaction")
	}
	path := os.Getenv(envSandboxCaptureOut)
	if path == "" {
		path = filepath.Join(t.TempDir(), "project-area-move.json")
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("exported %d project records, %d redactions, zero commits", len(fx.Items), len(fx.Redacted))
}
