//go:build e2e

package main

import (
	"os"
	"reflect"
	"testing"
)

func TestRestoreCancellationExample(t *testing.T) {
	if os.Getenv("THINGS_E2E_RESTORE_CANCELLATION_EXAMPLE") != "true" {
		skipOrFail(t, "set THINGS_E2E_RESTORE_CANCELLATION_EXAMPLE for the explicit restore run")
	}
	// These are the synthetic objects created by Actions run 47508680672.
	const runID = "e2e-20261205-1019-c3d3"
	const projectID = "GyEd8QjrudV3W4BnHKqALQ"
	const taskID = "GrxnVPJiAq7LXvf9Hp26bS"

	h := startSandboxHarness(t, harnessRun)
	project := h.getTask(t, projectID)
	task := h.getTask(t, taskID)
	prefix := sandboxRunPrefix(runID)
	if project.UUID != projectID || project.Type != "project" || project.Title != prefix+"cancel project" || project.Status != "open" ||
		task.UUID != taskID || task.Type != "task" || task.Title != prefix+"cancel to-do" || task.ProjectID != projectID || task.Status != "canceled" ||
		project.RecurrenceKind != "none" || task.RecurrenceKind != "none" {
		t.Fatal("sandbox objects do not match the known cancellation example")
	}

	for _, before := range []taskOutput{project, task} {
		current := h.getTask(t, before.UUID)
		if current.InTrash {
			if current.TrashSource != "direct" {
				t.Fatal("cannot restore an item that is only indirectly in the trash")
			}
			h.firewall.own(before.UUID, "Task6")
			h.act(t, "things_untrash_task", map[string]any{"uuid": before.UUID}, "restored")
		}
		after := h.getTask(t, before.UUID)
		before.Version, before.InTrash, before.TrashSource = after.Version, false, "none"
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("restore verification failed for sandbox object %s", before.UUID)
		}
	}
	if posts := h.cloud.stats().CommitPosts; posts != 0 {
		h.verifyWire(t)
		t.Logf("restore requests sent: %d", posts)
	}
	t.Logf("sandbox project %s is open and outside Trash; child %s is canceled and outside Trash", projectID, taskID)
}
