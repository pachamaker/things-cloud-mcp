//go:build e2e

package main

import "testing"

func TestPrepareProjectCancellationFixture(t *testing.T) {
	h := startSandboxHarness(t, harnessRun)
	ready := false
	t.Cleanup(func() {
		if !ready {
			h.cleanupRun(t)
		}
	})
	title := h.prefix + "Native project cancellation check"
	project := h.create(t, "things_create_project", map[string]any{"title": title})
	heading := h.create(t, "things_create_heading", map[string]any{"title": h.prefix + "Section", "project": project})
	direct := h.create(t, "things_create_task", map[string]any{"title": h.prefix + "Open direct task", "project": project})
	grouped := h.create(t, "things_create_task", map[string]any{"title": h.prefix + "Open task under heading", "heading": heading})
	closed := h.create(t, "things_create_task", map[string]any{"title": h.prefix + "Already completed task", "project": project})
	h.act(t, "things_complete_task", map[string]any{"uuid": closed}, "completed")
	for _, entry := range []struct{ id, kind, status, parent, group string }{
		{project, "project", "open", "", ""},
		{heading, "heading", "open", project, ""},
		{direct, "task", "open", project, ""},
		{grouped, "task", "open", project, heading},
		{closed, "task", "completed", project, ""},
	} {
		got := h.getTask(t, entry.id)
		if got.Type != entry.kind || got.Status != entry.status || got.ProjectID != entry.parent || got.HeadingID != entry.group || got.InTrash {
			t.Fatalf("synthetic fixture baseline not established: %s", publicTask(got))
		}
	}
	ready = true
	t.Logf("native cancellation fixture ready: project=%s heading=%s open_direct=%s open_grouped=%s completed=%s", project, heading, direct, grouped, closed)
}
