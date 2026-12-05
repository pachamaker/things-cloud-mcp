//go:build e2e

package main

import (
	"reflect"
	"testing"
)

func TestCancelTaskSandbox(t *testing.T) {
	h := startSandboxHarness(t, harnessRun)
	t.Cleanup(func() { h.cleanupRun(t) })
	var tag string
	for _, candidate := range listAllPages[tagOutput](h, t, "things_list_tags", nil) {
		if candidate.Title == "SEED tag" {
			if tag != "" {
				t.Fatal("sandbox tag SEED tag is ambiguous")
			}
			tag = candidate.UUID
		}
	}
	if tag == "" {
		t.Fatal("sandbox tag SEED tag is missing")
	}
	project := h.create(t, "things_create_project", map[string]any{"title": h.prefix + "cancel project"})
	title := h.prefix + "cancel to-do"
	uuid := h.create(t, "things_create_task", map[string]any{
		"title": title, "note": "Synthetic cancellation note", "project": project, "tags": tag,
	})
	before := h.getTask(t, uuid)
	if before.Type != "task" || before.Status != "open" || before.ProjectID != project || len(before.Tags) != 1 || before.Tags[0] != tag || before.Note == "" {
		t.Fatal("created sandbox task was missing required metadata")
	}
	posts := h.cloud.stats().CommitPosts
	if _, rejected := h.call(t, "things_cancel_task", map[string]any{"uuid": project}); !rejected || h.cloud.stats().CommitPosts != posts {
		t.Fatal("cancellation of a project was not rejected before POST")
	}
	if err := h.firewall.allowTaskCancellation(uuid); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"uuid": uuid}
	h.act(t, "things_cancel_task", args, "canceled")
	h.act(t, "things_cancel_task", args, "canceled")
	if h.cloud.stats().CommitPosts != posts+1 {
		t.Fatal("cancellation and replay must send exactly one commit")
	}
	after := h.getTask(t, uuid)
	if after.Status != "canceled" {
		t.Fatal("read-back did not return canceled")
	}
	before.Status, before.Version, before.CompletedAt = after.Status, after.Version, after.CompletedAt
	if !reflect.DeepEqual(before, after) {
		t.Fatal("cancellation changed task metadata outside of status and stop time")
	}
	if found := listAllPages[taskOutput](h, t, "things_search_tasks", map[string]any{"query": title, "scope": "open"}); len(found) != 0 {
		t.Fatal("canceled task remains in open search")
	}
	t.Log("verified cancellation, one POST, no-op replay, read-back and retained task fields")
}
