//go:build e2e

package main

import (
	"os"
	"testing"
)

func TestCaptureTaskCancellation(t *testing.T) {
	uuid := os.Getenv("THINGS_E2E_CANCEL_UUID")
	if uuid == "" && os.Getenv("THINGS_E2E_CANCEL_DISCOVER") != "true" {
		skipOrFail(t, "set THINGS_E2E_CANCEL_UUID or THINGS_E2E_CANCEL_DISCOVER=true")
	}
	if uuid != "" {
		if err := validateUUID("THINGS_E2E_CANCEL_UUID", uuid); err != nil {
			t.Fatal("THINGS_E2E_CANCEL_UUID must identify the canceled sandbox to-do")
		}
	}
	h := startSandboxHarness(t, harnessReadOnly)
	items, skipped, err := h.observer.itemsSince(0)
	if err != nil {
		t.Fatalf("read sandbox history: %s", h.red.redact(err.Error()))
	}
	fixture, err := buildTaskCancellationCapture(items, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if posts := h.cloud.stats().CommitPosts; posts != 0 {
		t.Fatalf("read-only capture attempted %d commits", posts)
	}
	fixture.Source = "read-only sandbox cancellation capture; record native client version and provenance separately"
	fixture.CapturedOn = h.today.String()
	fixture.HistoryHead = h.startIndex
	writeSandboxCapture(t, h, fixture, "task-cancellation.json")
	t.Logf("captured %s modification; %d decoded items in its slot, %d skipped across history; zero commits",
		fixture.Items[0].Kind, fixture.Items[0].SlotItems, skipped)
}
