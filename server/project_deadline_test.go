package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestProjectDeadline(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	add := func(fields string) string {
		id := generateUUID()
		cloud.histories[ki28KeyA] = append(cloud.histories[ki28KeyA], map[string]json.RawMessage{
			id: fmt.Appendf(nil, `{"t":0,"e":"Task6","p":{"tt":"Sample","nt":"Keep","st":1,"ix":42,%s}}`, fields),
		})
		return id
	}
	project := add(fmt.Sprintf(`"tp":1,"ss":0,"ar":[%q],"tg":[%q],"sr":1798761600`, generateUUID(), generateUUID()))
	invalid := []string{"invalid", generateUUID(), add(`"tp":0`), add(`"tp":2`), add(`"tp":1,"tr":true`), add(`"tp":1,"ss":3`), add(`"tp":1,"ss":2`), add(fmt.Sprintf(`"tp":1,"rt":[%q]`, generateUUID())), add(`"tp":1,"rr":{"fu":1}`)}
	startKI28Server(t, cloud).mustConnect()
	call := func(id string, d any) *mcp.CallToolResult {
		var req mcp.CallToolRequest
		req.Params.Arguments = map[string]any{"project_uuid": id, "deadline": d}
		res, err := mcpUpdateProject(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	posts := func() int { cloud.mu.Lock(); defer cloud.mu.Unlock(); return cloud.commits }
	get := func() taskOutput {
		var out taskOutput
		readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": project}), &out)
		out.Version = ""
		return out
	}
	before := get()
	today := ownerToday()
	for _, id := range invalid {
		if !call(id, today.String()).IsError {
			t.Fatalf("accepted ineligible target %s", id)
		}
	}
	for _, d := range []any{nil, 123, "", "2027-02-29", "4000-01-01", "4001-01-01", "9999-12-31", today.AddDays(-1).String()} {
		if !call(project, d).IsError {
			t.Fatalf("accepted deadline %v", d)
		}
	}
	if posts() != 0 {
		t.Fatal("invalid request sent a commit")
	}
	for i, d := range []string{today.String(), today.AddDays(10).String(), "none"} {
		for _, status := range []string{"updated", "unchanged"} {
			var got map[string]string
			readJSON(t, call(project, d), &got)
			if got["status"] != status || got["project_uuid"] != project || got["deadline"] != d || posts() != i+1 {
				t.Fatalf("unexpected result %v, posts %d", got, posts())
			}
		}
		cloud.mu.Lock()
		history := cloud.histories[ki28KeyA]
		last := history[len(history)-1]
		cloud.mu.Unlock()
		var update struct {
			Fields map[string]json.RawMessage `json:"p"`
		}
		if err := json.Unmarshal(last[project], &update); err != nil {
			t.Fatal(err)
		}
		if len(last) != 1 || len(update.Fields) != 2 || update.Fields["dd"] == nil || update.Fields["md"] == nil {
			t.Fatal("expected only the project deadline and modification timestamp")
		}
		before.Deadline = d
		if d == "none" {
			before.Deadline = ""
		}
		if after := get(); !reflect.DeepEqual(before, after) {
			t.Fatalf("want %+v, got %+v", before, after)
		}
	}
	cloud.update(func(c *ki28Cloud) { c.loseReply = "after" })
	if msg := toolErrorText(t, call(project, today.String()), nil); !strings.Contains(msg, "outcome unknown") {
		t.Fatal(msg)
	}
	if call(project, today.String()).IsError || posts() != 4 {
		t.Fatal("retry duplicated accepted update")
	}
	cloud.update(func(c *ki28Cloud) {
		c.beforeCommit = func() {
			c.histories[ki28KeyA] = append(c.histories[ki28KeyA], map[string]json.RawMessage{project: json.RawMessage(`{"t":1,"e":"Task6","p":{"ss":3}}`)})
			c.beforeCommit = nil
		}
	})
	if msg := toolErrorText(t, call(project, "none"), nil); !strings.Contains(msg, "conflict") || posts() != 5 {
		t.Fatal(msg)
	}
}
