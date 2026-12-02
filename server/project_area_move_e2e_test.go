//go:build e2e

package main

import (
	"os"
	"reflect"
	"testing"
)

func TestProjectAreaMoveSandbox(t *testing.T) {
	sourceTitle, targetTitle := os.Getenv("THINGS_E2E_MOVE_SOURCE_AREA"), os.Getenv("THINGS_E2E_MOVE_TARGET_AREA")
	if sourceTitle == "" || targetTitle == "" || sourceTitle == targetTitle {
		skipOrFail(t, "set two distinct existing sandbox Area titles for the project move")
	}
	h := startSandboxHarness(t, harnessRun)
	t.Cleanup(func() { h.cleanupRun(t) })
	areas := listAllPages[areaOutput](h, t, "things_list_areas", nil)
	findArea := func(title string) string {
		t.Helper()
		var id string
		for _, area := range areas {
			if area.Title == title {
				if id != "" {
					t.Fatal("configured sandbox Area title is ambiguous")
				}
				id = area.UUID
			}
		}
		if id == "" {
			t.Fatal("configured sandbox Area was not found")
		}
		return id
	}
	source, target := findArea(sourceTitle), findArea(targetTitle)

	title := func(s string) string { return h.prefix + s }
	project := h.create(t, "things_create_project", map[string]any{
		"title": title("Area move project"), "note": "synthetic note", "area": source, "deadline": h.today.AddDays(10).String(),
	})
	heading := h.create(t, "things_create_heading", map[string]any{"title": title("Area move heading"), "project": project})
	open := h.create(t, "things_create_task", map[string]any{
		"title": title("Area move open"), "heading": heading, "note": "synthetic child note",
		"when": h.today.AddDays(3).String(), "deadline": h.today.AddDays(8).String(),
	})
	closed := h.create(t, "things_create_task", map[string]any{"title": title("Area move completed"), "heading": heading})
	h.mustCall(t, "things_complete_task", map[string]any{"uuid": closed})
	h.create(t, "things_create_checklist_item", map[string]any{"title": title("Area move checklist"), "task_uuid": open})

	contents := func() ([]taskOutput, []checklistOutput) {
		t.Helper()
		children := []taskOutput{h.getTask(t, heading), h.getTask(t, open), h.getTask(t, closed)}
		for i := range children {
			children[i].Version = "" // The read version includes the account history cursor.
		}
		return children,
			listAllPages[checklistOutput](h, t, "things_list_checklist_items", map[string]any{"task_uuid": open})
	}
	children, checks := contents()
	before := h.getTask(t, project)
	if before.AreaID != source || children[1].HeadingID != heading || children[2].Status != "completed" || len(checks) != 1 {
		t.Fatal("synthetic project did not load the expected test contents")
	}

	posts := h.cloud.stats().CommitPosts
	_, isError := h.call(t, "things_move_project", map[string]any{"project_uuid": open, "area_uuid": target})
	if !isError || h.cloud.stats().CommitPosts != posts {
		t.Fatal("invalid source sent a commit")
	}
	if err := h.firewall.allowProjectAreaMove(project, target); err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"project_uuid": project, "area_uuid": target}
	moved := decodeAs[projectAreaMoveResult](t, "project move", h.mustCall(t, "things_move_project", args))
	if moved.Status != "moved" || moved.Project != project || moved.Area != target {
		t.Fatal("move returned unexpected project placement")
	}
	replay := decodeAs[projectAreaMoveResult](t, "project move replay", h.mustCall(t, "things_move_project", args))
	if replay.Status != "unchanged" || replay.Index != moved.Index || h.cloud.stats().CommitPosts != posts+1 {
		t.Fatal("replaying the move did not preserve the position or attempted a second commit")
	}
	if _, err := mirror.SyncNow(); err != nil {
		t.Fatalf("sync after project move: %s", h.red.redact(err.Error()))
	}
	after := h.getTask(t, project)
	if after.AreaID != target || after.Index != moved.Index {
		t.Fatal("project did not retain the target Area and position after sync")
	}
	before.AreaID, before.Index, before.Version = after.AreaID, after.Index, after.Version
	if !reflect.DeepEqual(before, after) {
		t.Fatal("project fields changed outside of placement")
	}
	afterChildren, afterChecks := contents()
	if !reflect.DeepEqual(children, afterChildren) || !reflect.DeepEqual(checks, afterChecks) {
		t.Fatal("project descendants or checklist changed")
	}
	t.Log("verified one sparse project commit, read-back, unchanged descendants and no-op replay")
}
