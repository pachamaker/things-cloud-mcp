package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestGuardedHeadingCreateSurvivesRestartAndLostCommitReply(t *testing.T) {
	triageCandidateWrites = true
	t.Cleanup(func() { triageCandidateWrites = false })
	for _, loss := range []string{"before", "after", "replaced"} {
		t.Run(loss, func(t *testing.T) {
			cloud := newKI28Cloud()
			cloud.acceptCommits = true
			cloud.loseReply = loss
			if loss == "replaced" {
				cloud.loseReply = "before"
			}
			project := generateUUID()
			cloud.histories[ki28KeyA] = []map[string]json.RawMessage{{
				project: json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Project","tp":1,"st":1}}`),
			}}
			srv := startKI28Server(t, cloud)
			srv.mustConnect()
			var page map[string]any
			readJSON(t, registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": project}), &page)
			var req mcp.CallToolRequest
			req.Params.Arguments = map[string]any{
				"title": "Test heading", "project": project,
				"request_id": "create-one", "expected_version": page["revision"],
			}
			first, err := mcpCreateHeading(context.Background(), req)
			if message := toolErrorText(t, first, err); !strings.Contains(message, "outcome unknown") {
				t.Fatalf("want lost response reported as uncertain, got %q", message)
			}
			srv.stop()
			if loss == "replaced" {
				cloud.update(func(c *ki28Cloud) {
					c.histories[ki28KeyA] = []map[string]json.RawMessage{{
						generateUUID(): json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Different project","tp":1,"st":1}}`),
					}}
				})
			}
			srv.mustConnect()
			result, err := mcpCreateHeading(context.Background(), req)
			if loss == "replaced" {
				if message := toolErrorText(t, result, err); !strings.Contains(message, "history changed at the original ancestor") {
					t.Fatal(message)
				}
				cloud.update(func(c *ki28Cloud) {
					if c.commits != 1 {
						t.Errorf("replaced history received a replay POST")
					}
				})
				return
			}
			if err != nil || result.IsError {
				t.Fatalf("replay did not resolve: %s", toolErrorText(t, result, err))
			}
			var got struct {
				UUID    string     `json:"uuid"`
				Heading taskOutput `json:"heading"`
			}
			readJSON(t, result, &got)
			if got.UUID == "" || got.Heading.UUID != got.UUID || got.Heading.Title != "Test heading" || got.Heading.ProjectID != project {
				t.Fatalf("unexpected read-back: %+v", got)
			}
			cloud.update(func(c *ki28Cloud) {
				wantPosts := 1
				if loss == "before" {
					wantPosts = 2
				}
				if c.commits != wantPosts || len(c.histories[ki28KeyA]) != 2 {
					t.Errorf("got %d POSTs and %d slots, expected %d POSTs and one appended slot", c.commits, len(c.histories[ki28KeyA]), wantPosts)
				}
			})
			req.Params.Arguments.(map[string]any)["title"] = "Different title"
			bad, err := mcpCreateHeading(context.Background(), req)
			if message := toolErrorText(t, bad, err); !strings.Contains(message, "request_id") {
				t.Fatalf("changed intent with same ID: %q", message)
			}
		})
	}
}

func expectTriageError(t *testing.T, run func() (*mcp.CallToolResult, error), code string) {
	t.Helper()
	res, err := run()
	if message := toolErrorText(t, res, err); !strings.Contains(message, code) {
		t.Fatalf("want %q, got %q", code, message)
	}
}

func TestGuardedProjectTriageRejectsStaleAndUnverifiedWrites(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	project, a, b := generateUUID(), generateUUID(), generateUUID()
	cloud.histories[ki28KeyA] = []map[string]json.RawMessage{{
		project: json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Project","tp":1,"st":1}}`),
		a:       fmt.Appendf(nil, `{"t":0,"e":"Task6","p":{"tt":"A","tp":2,"st":1,"ix":0,"pr":[%q]}}`, project),
		b:       fmt.Appendf(nil, `{"t":0,"e":"Task6","p":{"tt":"B","tp":2,"st":1,"ix":1,"pr":[%q]}}`, project),
	}}
	srv := startKI28Server(t, cloud)
	srv.mustConnect()
	detail := func(id string) taskOutput {
		var got taskOutput
		readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": id}), &got)
		return got
	}
	initial := detail(a).Version
	cloud.addTask(ki28KeyA, "concurrent object")
	expectTriageError(t, func() (*mcp.CallToolResult, error) {
		return mcpDeleteHeading(context.Background(), readRequest(map[string]any{
			"heading_uuid": a, "request_id": "stale", "expected_version": initial,
		}))
	}, "stale version")
	valid := detail(a).Version
	expectTriageError(t, func() (*mcp.CallToolResult, error) {
		return mcpEditHeading(context.Background(), readRequest(map[string]any{
			"heading_uuid": a, "title": "Changed", "request_id": "unsupported-rename", "expected_version": valid,
		}))
	}, "not supported yet")
	var page readPage[taskOutput]
	readJSON(t, registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": project}), &page)
	expectTriageError(t, func() (*mcp.CallToolResult, error) {
		return mcpCreateHeading(context.Background(), readRequest(map[string]any{
			"title": "Candidate", "project": project, "request_id": "unverified-create", "expected_version": page.Revision,
		}))
	}, "not supported yet")
	res := mcpTriageReorder(readRequest(map[string]any{
		"project_uuid": project, "request_id": "unsupported-order", "expected_version": page.Revision, "ordered_uuids": []string{b, a},
	}), true)
	if text := toolErrorText(t, res, nil); !strings.Contains(text, "not supported yet") {
		t.Fatal(text)
	}

	cloud.update(func(c *ki28Cloud) {
		if c.commits != 0 {
			t.Errorf("rejected operations made %d POSTs", c.commits)
		}
	})
	args := readRequest(map[string]any{"heading_uuid": a, "request_id": "empty", "expected_version": valid})
	for range 2 {
		res, err := mcpDeleteHeading(context.Background(), args)
		if err != nil || res.IsError {
			t.Fatal(toolErrorText(t, res, err))
		}
	}
	cloud.update(func(c *ki28Cloud) {
		if c.commits != 1 {
			t.Errorf("empty heading deletion was not idempotent: %d attempts", c.commits)
		}
	})
	if got := detail(a); got.TrashSource != "direct" || got.ProjectID != project {
		t.Fatalf("wrong heading state after deletion: %+v", got)
	}
}

func TestGuardedDeleteReportsConfirmedCommitWhenReadBackFails(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	project, heading := generateUUID(), generateUUID()
	cloud.histories[ki28KeyA] = []map[string]json.RawMessage{{
		project: json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Project","tp":1,"st":1}}`),
		heading: fmt.Appendf(nil, `{"t":0,"e":"Task6","p":{"tt":"Heading","tp":2,"st":1,"pr":[%q]}}`, project),
	}}
	srv := startKI28Server(t, cloud)
	srv.mustConnect()
	var got taskOutput
	readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": heading}), &got)
	cloud.update(func(c *ki28Cloud) {
		c.beforeCommit = func() {
			c.broken[ki28KeyA] = true
			c.beforeCommit = nil
		}
	})
	args := readRequest(map[string]any{
		"heading_uuid": heading, "request_id": "readback-failure", "expected_version": got.Version,
	})
	expectTriageError(t, func() (*mcp.CallToolResult, error) {
		return mcpDeleteHeading(context.Background(), args)
	}, "write confirmed for")
	cloud.update(func(c *ki28Cloud) { c.broken[ki28KeyA] = false })
	srv.stop()
	srv.mustConnect()
	res, err := mcpDeleteHeading(context.Background(), args)
	if err != nil || res.IsError {
		t.Fatal(toolErrorText(t, res, err))
	}
	cloud.update(func(c *ki28Cloud) {
		if c.commits != 1 {
			t.Errorf("failed read-back led to another POST")
		}
	})
}

func TestGuardedProjectMoveReturnsCompactReadBackForLongNote(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	project, task := generateUUID(), generateUUID()
	note := strings.Repeat("large note content ", maxReadBytes/8)
	taskCreate, err := json.Marshal(map[string]any{"t": 0, "e": "Task6", "p": map[string]any{
		"tt": "Task", "tp": 0, "st": 1, "nt": textNote(note),
	}})
	if err != nil {
		t.Fatal(err)
	}
	cloud.histories[ki28KeyA] = []map[string]json.RawMessage{{
		project: json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Project","tp":1,"st":1}}`),
		task:    taskCreate,
	}}
	srv := startKI28Server(t, cloud)
	srv.mustConnect()
	var before taskOutput
	readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": task}), &before)
	args := readRequest(map[string]any{
		"uuid": task, "project": project, "request_id": "move-long-note", "expected_version": before.Version,
	})
	res, err := mcpEditTask(context.Background(), args)
	if err != nil || res.IsError {
		t.Fatal(toolErrorText(t, res, err))
	}
	var moved struct {
		Status string
		Task   taskOutput
	}
	readJSON(t, res, &moved)
	stored, err := mirrorState().Task(task)
	if err != nil || stored == nil || stored.Note != note || moved.Status != "updated" || moved.Task.ProjectID != project {
		t.Fatal("move lost note data or returned incorrect placement")
	}
}

func TestGuardedDeleteDoesNotReplayAfterTruncationToIdenticalPrefix(t *testing.T) {
	for _, confirmed := range []bool{false, true} {
		t.Run(fmt.Sprint(confirmed), func(t *testing.T) {
			cloud := newKI28Cloud()
			cloud.acceptCommits = true
			if !confirmed {
				cloud.loseReply = "after"
			}
			project, heading := generateUUID(), generateUUID()
			prefix := map[string]json.RawMessage{
				project: json.RawMessage(`{"t":0,"e":"Task6","p":{"tt":"Project","tp":1,"st":1}}`),
				heading: fmt.Appendf(nil, `{"t":0,"e":"Task6","p":{"tt":"Heading","tp":2,"st":1,"pr":[%q]}}`, project),
			}
			cloud.histories[ki28KeyA] = []map[string]json.RawMessage{prefix}
			srv := startKI28Server(t, cloud)
			srv.mustConnect()
			var got taskOutput
			readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": heading}), &got)
			args := readRequest(map[string]any{
				"heading_uuid": heading, "request_id": "prior-generation", "expected_version": got.Version,
			})
			res, err := mcpDeleteHeading(context.Background(), args)
			if err != nil || res.IsError == confirmed {
				t.Fatalf("unexpected first write result: %#v %v", res, err)
			}
			if _, err := mirror.SyncNow(); err != nil {
				t.Fatal(err)
			}
			srv.stop()
			cloud.update(func(c *ki28Cloud) {
				c.histories[ki28KeyA] = []map[string]json.RawMessage{prefix}
			})
			srv.mustConnect()
			expectTriageError(t, func() (*mcp.CallToolResult, error) {
				return mcpDeleteHeading(context.Background(), args)
			}, "mirror was rebuilt")
			cloud.update(func(c *ki28Cloud) {
				if c.commits != 1 {
					t.Errorf("same prefix in replacement history received another POST")
				}
			})
		})
	}
}
