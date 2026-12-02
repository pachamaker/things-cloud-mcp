package main

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/mark3labs/mcp-go/mcp"
)

func TestMoveProjectToArea(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	source, target, project, neighbor := generateUUID(), generateUUID(), generateUUID(), generateUUID()
	heading, todo, completed, instance, template, checklist := generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID()
	entry := func(id, kind string, payload map[string]any) {
		t.Helper()
		value, err := json.Marshal(map[string]any{"t": 0, "e": kind, "p": payload})
		if err != nil {
			t.Fatal(err)
		}
		cloud.histories[ki28KeyA] = append(cloud.histories[ki28KeyA], map[string]json.RawMessage{id: value})
	}
	entry(source, "Area3", map[string]any{"tt": "Source"})
	entry(target, "Area3", map[string]any{"tt": "Target"})
	projectFields := func(id string, index int) map[string]any {
		return map[string]any{"tp": 1, "tt": "Project", "nt": "Notes", "ss": 0, "st": 1, "ar": []string{id}, "ix": index, "rr": nil, "rp": nil, "rt": []string{}}
	}
	entry(project, "Task7", projectFields(source, -1138))
	entry(neighbor, "Task7", projectFields(target, -2076))
	entry(heading, "Task7", map[string]any{"tp": 2, "tt": "Heading", "pr": []string{project}, "ix": 2})
	tag := generateUUID()
	entry(tag, "Tag4", map[string]any{"tt": "Test tag"})
	entry(todo, "Task7", map[string]any{
		"tp": 0, "tt": "Todo", "nt": "Child notes", "pr": []string{project}, "agr": []string{heading}, "ix": 3,
		"st": 2, "sr": 1791676800, "dd": 1791763200, "ato": 3600, "tg": []string{tag},
	})
	entry(completed, "Task7", map[string]any{"tp": 0, "tt": "Done", "pr": []string{project}, "ss": 3, "ix": 4})
	entry(template, "Task7", map[string]any{
		"tp": 0, "tt": "Weekly template", "pr": []string{project}, "st": 2,
		"rr": json.RawMessage(`{"fu":256,"fa":1,"tp":0,"of":[{"dy":0}],"rrv":4,"ia":1791676800,"sr":1791676800,"ed":64092211200,"rc":0,"ts":0}`),
	})
	entry(instance, "Task7", map[string]any{"tp": 0, "tt": "Repeating instance", "pr": []string{project}, "rt": []string{template}, "ix": 5})
	entry(checklist, "ChecklistItem3", map[string]any{"tt": "Step", "ts": []string{todo}, "ix": 0})
	s := startKI28Server(t, cloud)
	s.mustConnect()
	type projectContents struct {
		tasks     []*things.Task
		checklist []*things.CheckListItem
	}
	readContents := func() projectContents {
		t.Helper()
		var result projectContents
		if err := mirror.withRead(func(r readModel, _ readRevisionState) error {
			for _, id := range []string{heading, todo, completed, instance, template} {
				child, err := r.mirror.Task(id)
				if err != nil {
					return err
				}
				if child == nil || !slices.Equal(child.ParentTaskIDs, []string{project}) {
					t.Fatal("child has no project")
				}
				result.tasks = append(result.tasks, child)
			}
			var err error
			result.checklist, err = r.mirror.(interface {
				ChecklistItems(string) ([]*things.CheckListItem, error)
			}).ChecklistItems(todo)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := readContents()
	regular := before.tasks[1]
	if len(before.checklist) != 1 || before.checklist[0].UUID != checklist ||
		!slices.Equal(regular.ActionGroupIDs, []string{heading}) || !slices.Equal(regular.TagIDs, []string{tag}) ||
		regular.ScheduledDate == nil || regular.DeadlineDate == nil || regular.AlarmTimeOffset == nil ||
		before.tasks[2].Status != things.TaskStatusCompleted || !before.tasks[4].IsRepeatingTemplate() ||
		!slices.Equal(before.tasks[3].RecurrenceIDs, []string{template}) {
		t.Fatal("synthetic project did not load the expected test contents")
	}

	call := func(project, area string) *mcp.CallToolResult {
		t.Helper()
		var req mcp.CallToolRequest
		req.Params.Arguments = map[string]any{"project_uuid": project, "area_uuid": area}
		result, err := mcpMoveProject(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	verify := func(result *mcp.CallToolResult, status string, index int) {
		t.Helper()
		if result.IsError {
			t.Fatalf("unexpected MCP error: %+v", result.Content)
		}
		var actual projectAreaMoveResult
		if err := json.Unmarshal([]byte(result.Content[0].(mcp.TextContent).Text), &actual); err != nil {
			t.Fatal(err)
		}
		if want := (projectAreaMoveResult{Status: status, Project: project, Area: target, Index: index}); actual != want {
			t.Fatalf("result = %+v, want %+v", actual, want)
		}
	}
	posts := func() int {
		cloud.mu.Lock()
		defer cloud.mu.Unlock()
		return cloud.commits
	}

	for _, invalid := range [][2]string{{"invalid", target}, {project, "invalid"}, {todo, target}, {source, target}, {generateUUID(), target}, {project, todo}, {project, generateUUID()}} {
		if result := call(invalid[0], invalid[1]); !result.IsError {
			t.Errorf("invalid move accepted: %+v", invalid)
		}
	}
	if posts() != 0 {
		t.Fatal("invalid input sent a commit")
	}

	t.Run("stale placement snapshot conflicts before POST", func(t *testing.T) {
		err := mirror.withRead(func(_ readModel, checked readRevisionState) error {
			// A native commit advances Cloud after MCP reads the snapshot.
			cloud.addTask(ki28KeyA, "Concurrent task")
			return writeProjectAreaMove(checked.Identity, projectAreaMoveResult{
				Project: project, Area: target, Index: -2077,
			})
		})
		if !errors.Is(err, errTriageConflict) || posts() != 0 {
			t.Fatalf("want conflict before POST, got error %v and %d POSTs", err, posts())
		}
	})

	verify(call(project, target), "moved", -2077)
	verify(call(project, target), "unchanged", -2077)
	if posts() != 1 {
		t.Fatalf("move plus no-op sent %d commits", posts())
	}
	cloud.mu.Lock()
	slot := cloud.histories[ki28KeyA][len(cloud.histories[ki28KeyA])-1]
	cloud.mu.Unlock()
	var event struct {
		Action  int                        `json:"t"`
		Kind    string                     `json:"e"`
		Payload map[string]json.RawMessage `json:"p"`
	}
	if len(slot) != 1 || json.Unmarshal(slot[project], &event) != nil || event.Action != 1 || event.Kind != "Task7" {
		t.Fatal("commit must modify only the original Task7 project")
	}
	if fields := slices.Sorted(maps.Keys(event.Payload)); !slices.Equal(fields, []string{"ar", "ix", "md"}) {
		t.Fatalf("unexpected write fields: %v", fields)
	}

	s.stop()
	s.mustConnect()
	if err := mirror.withRead(func(r readModel, _ readRevisionState) error {
		p, err := r.mirror.Task(project)
		if err != nil {
			return err
		}
		if p == nil || !projectInArea(p, target) || p.Index != -2077 || p.Note != "Notes" {
			t.Fatal("project placement or notes changed after reconnect")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if after := readContents(); !reflect.DeepEqual(before, after) {
		t.Fatal("project descendants or checklist changed after reconnect")
	}

	cloud.update(func(c *ki28Cloud) { c.loseReply = "after" })
	if _, err := moveProjectToArea(project, source); err == nil || !strings.Contains(err.Error(), "outcome unknown") {
		t.Fatalf("lost response error = %v", err)
	}
	if result, err := moveProjectToArea(project, source); err != nil || result.Status != "unchanged" || posts() != 2 {
		t.Fatalf("retry after lost response = %+v, %v, commits = %d", result, err, posts())
	}
}

func TestProjectAreaMoveFirewall(t *testing.T) {
	project, target := generateUUID(), generateUUID()
	f := newWriteFirewall(time.Now, time.UTC)
	f.setMode(firewallWrites)
	items := []wireItem{{UUID: project, Action: 1, Kind: "Task7", Payload: map[string]json.RawMessage{
		"ar": json.RawMessage(`["` + target + `"]`),
		"ix": json.RawMessage(`-2077`),
		"md": json.RawMessage(`1796237586.18`),
	}}}

	if err := f.allowProjectAreaMove(project, target); err == nil {
		t.Fatal("firewall issued a permit for an unowned project")
	}
	f.own(project, "Task6")
	if err := f.allowProjectAreaMove(project, target); err != nil {
		t.Fatal(err)
	}
	if err := f.check(append(slices.Clone(items), items[0])); err == nil {
		t.Fatal("firewall allowed a multi-object commit")
	}
	if err := f.check(items); err != nil {
		t.Fatal(err)
	}
	f.committed(items)
	if err := f.check(items); err == nil {
		t.Fatal("firewall reused a consumed permit")
	}
}
