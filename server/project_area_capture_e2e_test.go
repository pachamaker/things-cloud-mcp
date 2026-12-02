//go:build e2e

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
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
	if os.Getenv("THINGS_E2E_PROJECT_AREA_DISCOVER") == "true" {
		var event *projectAreaEvent
		if selection := os.Getenv("THINGS_E2E_PROJECT_AREA_EVENT"); selection != "" {
			moveText, priorText, separated := strings.Cut(selection, ":")
			move, moveErr := strconv.Atoi(moveText)
			prior, priorErr := strconv.Atoi(priorText)
			if !separated || moveErr != nil || priorErr != nil || prior < 0 || move <= prior {
				t.Fatal("expected a move slot and preceding Area record as move:previous")
			}
			event = &projectAreaEvent{move, prior}
		}
		report, err := discoverProjectAreaMoves(items, event)
		if err != nil {
			t.Fatal(err)
		}
		if report.Fixture != nil {
			report.Fixture.CapturedOn = h.today.String()
			report.Fixture.HistoryHead = h.startIndex
		}
		writeProjectAreaCapture(t, h, report)
		t.Logf("scanned %d history items; project Area moves: Task6=%d Task7=%d; zero commits",
			len(items), report.Task6, report.Task7)
		return
	}
	fx, err := buildProjectAreaCapture(items)
	if err != nil {
		t.Fatal(err)
	}
	fx.Source = "read-only sandbox project Area move; record native client version and provenance separately"
	fx.CapturedOn = h.today.String()
	fx.HistoryHead = h.startIndex
	writeProjectAreaCapture(t, h, fx)
	t.Logf("exported %d project records, %d redactions, zero commits", len(fx.Items), len(fx.Redacted))
}

func writeProjectAreaCapture(t *testing.T, h *sandboxHarness, data any) {
	t.Helper()
	var buf bytes.Buffer
	if err := encodeCaptureJSON(&buf, data, "  "); err != nil {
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

}
