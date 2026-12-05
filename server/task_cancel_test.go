package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestTaskCancellationCaptureMatchesWrite(t *testing.T) {
	raw, err := os.ReadFile("../testdata/captures/task-cancellation-2026-12-05.json")
	if err != nil {
		t.Fatal(err)
	}
	var capture captureFixture
	if err := json.Unmarshal(raw, &capture); err != nil || len(capture.Items) != 1 {
		t.Fatalf("expected one captured item: %v", err)
	}
	item := capture.Items[0]
	encoded, err := json.Marshal(taskCancellationEnvelope(item.UUID, 1793464169.1727569))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Action int                        `json:"t"`
		Kind   string                     `json:"e"`
		Fields map[string]json.RawMessage `json:"p"`
	}
	var observed map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(item.Payload, &observed); err != nil {
		t.Fatal(err)
	}
	if got.Action != item.Action || got.Kind != item.Kind || !slices.Equal(slices.Sorted(maps.Keys(got.Fields)), slices.Sorted(maps.Keys(observed))) ||
		string(got.Fields["ss"]) != string(observed["ss"]) {
		t.Fatalf("write does not match the observed action, kind, fields and status: %s", encoded)
	}
	for _, key := range []string{"sp", "md"} {
		value, ok := jsonFloat(got.Fields[key])
		if !ok || value <= 0 {
			t.Errorf("%s is not a positive instant: %s", key, got.Fields[key])
		}
	}
}

func TestTaskCancellationFirewall(t *testing.T) {
	uuid := generateUUID()
	f := newWriteFirewall(time.Now, time.UTC)
	f.setMode(firewallWrites)
	if err := f.allowTaskCancellation(uuid); err == nil {
		t.Fatal("an unowned task received a cancellation permit")
	}
	f.own(uuid, "Task6")
	if err := f.allowTaskCancellation(uuid); err != nil {
		t.Fatal(err)
	}
	item := wireItem{UUID: uuid, Kind: "Task7", Action: 1, Payload: map[string]json.RawMessage{
		"ss": json.RawMessage(`2`), "sp": json.RawMessage(`1793464169.1727569`), "md": json.RawMessage(`1793464169.1727819`),
	}}
	if err := f.check([]wireItem{item, item}); err == nil {
		t.Fatal("allowed a multi-item cancellation commit")
	}
	if err := f.check([]wireItem{item}); err != nil {
		t.Fatal(err)
	}
	f.committed([]wireItem{item})
	if err := f.check([]wireItem{item}); err == nil {
		t.Fatal("allowed a second commit with the same cancellation permit")
	}
}

func TestCancelTask_KI10(t *testing.T) {
	cloud := newKI28Cloud()
	cloud.acceptCommits = true
	project, tag, regular, racing, lost, done, trashed, repeating := generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID(), generateUUID()
	trashedProject, hidden := generateUUID(), generateUUID()
	plain := `{"tp":0,"ss":0,"st":1,"tt":"Test to-do","rr":null,"rp":null,"rt":[]}`
	add := func(id, fields string) {
		cloud.histories[ki28KeyA] = append(cloud.histories[ki28KeyA], map[string]json.RawMessage{
			id: fmt.Appendf(nil, `{"t":0,"e":"Task7","p":%s}`, fields),
		})
	}
	add(project, `{"tp":1,"ss":0,"st":1,"tt":"Project"}`)
	add(regular, fmt.Sprintf(`{"tp":0,"ss":0,"st":1,"tt":"Original","nt":"Original notes","pr":[%q],"tg":[%q],"rr":null,"rp":null,"rt":[]}`, project, tag))
	add(racing, plain)
	add(lost, plain)
	add(done, strings.Replace(plain, `"ss":0`, `"ss":3`, 1))
	add(trashed, strings.Replace(plain, `"ss":0`, `"ss":0,"tr":true`, 1))
	add(trashedProject, `{"tp":1,"ss":0,"st":1,"tr":true,"tt":"Trashed project"}`)
	add(hidden, strings.Replace(plain, `"ss":0`, fmt.Sprintf(`"ss":0,"pr":[%q]`, trashedProject), 1))
	add(repeating, strings.Replace(plain, `"rt":[]`, fmt.Sprintf(`"rt":[%q]`, generateUUID()), 1))
	s := startKI28Server(t, cloud)
	s.mustConnect()

	call := func(id string) *mcp.CallToolResult {
		t.Helper()
		var req mcp.CallToolRequest
		req.Params.Arguments = map[string]any{"uuid": id}
		result, err := mcpCancelTask(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	posts := func() int {
		cloud.mu.Lock()
		defer cloud.mu.Unlock()
		return cloud.commits
	}
	get := func(id string) taskOutput {
		t.Helper()
		var got taskOutput
		readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": id}), &got)
		return got
	}
	before := get(regular)
	for _, id := range []string{"invalid", generateUUID(), project, done, trashed, hidden, repeating} {
		if result := call(id); !result.IsError {
			t.Fatal("an ineligible target was accepted")
		}
	}
	if posts() != 0 {
		t.Fatal("ineligible target sent a commit")
	}
	for range 2 {
		var result map[string]string
		readJSON(t, call(regular), &result)
		if result["status"] != "canceled" || result["uuid"] != regular {
			t.Fatalf("unexpected cancellation result: %v", result)
		}
	}
	if after := get(regular); after.Status != "canceled" || after.Note != before.Note || after.ProjectID != project || !slices.Equal(after.Tags, []string{tag}) || posts() != 1 {
		t.Fatal("cancellation did not preserve the notes, project and tags, or repeat sent another commit")
	}
	var open struct{ Items []taskOutput }
	readJSON(t, registeredRead(t, "things_search_tasks", map[string]any{"query": "Original", "scope": "open"}), &open)
	if len(open.Items) != 0 {
		t.Fatal("canceled task remains in open search")
	}

	cloud.update(func(c *ki28Cloud) {
		c.beforeCommit = func() {
			c.histories[ki28KeyA] = append(c.histories[ki28KeyA], map[string]json.RawMessage{
				racing: json.RawMessage(`{"t":1,"e":"Task7","p":{"ss":3,"sp":1793464169.1727569,"md":1793464169.1727819}}`),
			})
			c.beforeCommit = nil
		}
	})
	message := toolErrorText(t, call(racing), nil)
	if _, err := mirror.SyncNow(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(message, "conflict") || posts() != 2 || get(racing).Status != "completed" {
		t.Fatalf("concurrent completion was not preserved: %s", message)
	}
	cloud.update(func(c *ki28Cloud) { c.loseReply = "after" })
	if message := toolErrorText(t, call(lost), nil); !strings.Contains(message, "outcome unknown") {
		t.Fatalf("ambiguous write: %s", message)
	}
	if result := call(lost); result.IsError || posts() != 3 || get(lost).Status != "canceled" {
		t.Fatal("retry after an accepted write with lost response must not send another commit")
	}
}
