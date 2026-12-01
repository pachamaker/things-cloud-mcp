//go:build e2e && fakecloud

package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSandboxProjectTriageCandidate(t *testing.T) {
	triageCandidateWrites = true
	t.Cleanup(func() { triageCandidateWrites = false })
	h := startSandboxHarness(t, harnessRun)
	t.Cleanup(func() { h.cleanupRun(t) })
	title := func(value string) string { return h.prefix + value }

	project := h.create(t, "things_create_project", map[string]any{"title": title("triage project")})
	heading := func(value string) string {
		return h.create(t, "things_create_heading", map[string]any{"title": title(value), "project": project})
	}
	a, b := heading("A"), heading("B")
	list := func() readPage[taskOutput] {
		return decodeAs[readPage[taskOutput]](t, "project tasks", h.mustCall(t, "things_list_project_tasks", map[string]any{"project_uuid": project}))
	}
	reorder := func(tool string, args map[string]any, order []string) {
		t.Helper()
		args["project_uuid"] = project
		args["expected_version"] = list().Revision
		args["ordered_uuids"] = order
		out := decodeAs[struct {
			Status string   `json:"status"`
			Order  []string `json:"ordered_uuids"`
		}](t, tool, h.mustCall(t, tool, args))
		if out.Status != "reordered" || !slices.Equal(out.Order, order) {
			t.Fatalf("%s read back a different order", tool)
		}
	}
	reorder("things_reorder_headings", map[string]any{"request_id": "reorder-heading"}, []string{b, a})
	page := list()
	if page.Headings == nil || len(*page.Headings) != 2 || (*page.Headings)[0].UUID != b {
		t.Fatal("project listing did not preserve the new heading order")
	}

	out := h.mustCall(t, "things_edit_heading", map[string]any{
		"heading_uuid": a, "title": title("Renamed A"), "request_id": "rename-a", "expected_version": h.getTask(t, a).Version,
	})
	if rename := decodeAs[struct{ Heading taskOutput }](t, "rename", out); rename.Heading.Title != title("Renamed A") {
		t.Fatal("heading rename missing from read-back")
	}

	when := h.today.AddDays(7).String()
	deadline := h.today.AddDays(14).String()
	tag := h.create(t, "things_create_tag", map[string]any{"title": title("triage tag")})
	createTask := func(value string) string {
		return h.create(t, "things_create_task", map[string]any{
			"title": title(value), "heading": a, "note": "note", "when": when, "deadline": deadline, "tags": tag,
		})
	}
	one, two := createTask("one"), createTask("two")
	for i, target := range []string{b, a} {
		h.mustCall(t, "things_edit_task", map[string]any{
			"uuid": one, "heading": target, "expected_version": h.getTask(t, one).Version,
			"request_id": []string{"move-to-b", "move-back-to-a"}[i],
		})
		if got := h.getTask(t, one); got.HeadingID != target || got.ProjectID != project {
			t.Fatal("guarded move read back the wrong container")
		}
	}
	h.create(t, "things_create_checklist_item", map[string]any{"title": title("step 1"), "task_uuid": one})
	h.create(t, "things_create_checklist_item", map[string]any{"title": title("step 2"), "task_uuid": one})
	checklist := func() []checklistOutput {
		return listAllPages[checklistOutput](h, t, "things_list_checklist_items", map[string]any{"task_uuid": one})
	}
	originalChecklist := checklist()
	reorder("things_reorder_tasks", map[string]any{"request_id": "reorder-tasks", "heading_uuid": a}, []string{two, one})

	posts := h.cloud.stats().CommitPosts
	message, isErr := h.call(t, "things_delete_heading", map[string]any{
		"heading_uuid": a, "request_id": "reject-delete", "expected_version": h.getTask(t, a).Version,
	})
	if !isErr || !strings.Contains(message, "nonempty heading") || h.cloud.stats().CommitPosts != posts {
		t.Fatal("nonempty deletion without strategy submitted a write")
	}
	args := map[string]any{
		"heading_uuid": a, "move_to": b, "request_id": "transfer-and-delete", "expected_version": h.getTask(t, a).Version,
	}
	h.mustCall(t, "things_delete_heading", args)
	h.mustCall(t, "things_delete_heading", args)
	if h.cloud.stats().CommitPosts != posts+1 {
		t.Fatal("transfer and trash must occupy one commit even after replay")
	}
	if got := h.getTask(t, a); got.TrashSource != "direct" {
		t.Fatal("source heading not in Trash")
	}
	items := list().Items
	if len(items) != 2 || items[0].UUID != two || items[1].UUID != one {
		t.Fatal("tasks lost their relative order on transfer")
	}
	for _, id := range []string{one, two} {
		got := h.getTask(t, id)
		if got.HeadingID != b || got.ProjectID != project || got.Note != "note" ||
			got.ScheduledFor != when || got.Deadline != deadline || !slices.Equal(got.Tags, []string{tag}) {
			t.Fatal("transfer did not preserve task data")
		}
	}
	if !reflect.DeepEqual(originalChecklist, checklist()) {
		t.Fatal("transfer did not preserve checklist")
	}
	h.act(t, "things_untrash_task", map[string]any{"uuid": a}, "restored")
	if h.getTask(t, a).InTrash || h.getTask(t, one).HeadingID != b {
		t.Fatal("restoring heading changed task placement")
	}
	h.verifyWire(t)
}
