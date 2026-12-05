//go:build e2e

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

type projectCancellationEvent struct {
	Slot        int            `json:"slot"`
	Kind        string         `json:"kind"`
	ProjectKeys []string       `json:"project_keys"`
	SlotItems   int            `json:"slot_items"`
	Transitions map[string]int `json:"descendant_transitions"`
	MemberEdits map[string]int `json:"descendant_edits_in_slot"`
}

func TestDiscoverProjectCancellation(t *testing.T) {
	if os.Getenv(envSandboxCaptureOut) == "" {
		skipOrFail(t, "set THINGS_E2E_CAPTURE_OUT for the explicit discovery run")
	}
	h := startSandboxHarness(t, harnessReadOnly)
	items, skipped, err := h.observer.itemsSince(0)
	if err != nil {
		t.Fatalf("read sandbox history: %s", h.red.redact(err.Error()))
	}
	if posts := h.cloud.stats().CommitPosts; posts != 0 {
		t.Fatalf("read-only discovery attempted %d commits", posts)
	}
	events := findProjectCancellations(items)
	writeProjectAreaCapture(t, h, map[string]any{"head": h.startIndex, "skipped": skipped, "events": events})
	t.Logf("found %d existing project cancellations; examined %d items with %d skipped; zero commits", len(events), len(items), skipped)
}

func findProjectCancellations(items []wireItem) []projectCancellationEvent {
	projects := make(map[string]bool)
	for _, item := range items {
		if tp, ok := jsonInt(item.Payload["tp"]); item.Action == 0 && ok && tp == 1 && strings.HasPrefix(item.Kind, "Task") {
			projects[item.UUID] = true
		}
	}
	results := []projectCancellationEvent{}
	for i, item := range items {
		status, ok := jsonInt(item.Payload["ss"])
		if !projects[item.UUID] || item.Action != 1 || !ok || status != 2 || (item.Kind != "Task6" && item.Kind != "Task7") {
			continue
		}
		start, end := i, i+1
		for start > 0 && items[start-1].ServerIndex == item.ServerIndex {
			start--
		}
		for end < len(items) && items[end].ServerIndex == item.ServerIndex {
			end++
		}
		before := foldHistory(items[:start])
		project := before[item.UUID]
		if project == nil || string(project.Fields["tp"]) != "1" || string(project.Fields["ss"]) != "0" || string(project.Fields["tr"]) == "true" {
			continue
		}
		after := foldHistory(items[:end])
		members := projectCancellationMembers(before, item.UUID)
		result := projectCancellationEvent{
			Slot: item.ServerIndex, Kind: item.Kind, ProjectKeys: projectCancellationKeys(item.Payload), SlotItems: end - start,
			Transitions: map[string]int{}, MemberEdits: map[string]int{},
		}
		for id, role := range members {
			result.Transitions[role+" "+projectCancellationState(before[id])+" -> "+projectCancellationState(after[id])]++
		}
		for _, change := range items[start:end] {
			if role := members[change.UUID]; role != "" {
				result.MemberEdits[fmt.Sprintf("%s t=%d %s", role, change.Action, strings.Join(projectCancellationKeys(change.Payload), ","))]++
			}
		}
		results = append(results, result)
	}
	return results
}

func projectCancellationKeys(payload map[string]json.RawMessage) []string {
	keys := sortedKeys(payload)
	for i, key := range keys {
		if !captureKey.MatchString(key) {
			keys[i] = "redacted"
		}
	}
	return keys
}

func projectCancellationMembers(state map[string]*foldedEntity, project string) map[string]string {
	children := map[string][]string{}
	for id, entity := range state {
		if !hasKindPrefix(entity, "Task") {
			continue
		}
		for _, parent := range append(jsonIDs(entity.Fields["pr"]), jsonIDs(entity.Fields["agr"])...) {
			children[parent] = append(children[parent], id)
		}
	}
	roles := map[string]string{project: "project"}
	parents := []string{project}
	for len(parents) > 0 {
		parent := parents[0]
		parents = parents[1:]
		for _, id := range children[parent] {
			if roles[id] != "" {
				continue
			}
			role := "descendant"
			switch {
			case string(state[id].Fields["tp"]) == "2":
				role = "heading"
			case len(jsonIDs(state[id].Fields["rt"])) != 0:
				role = "repeat instance"
			case len(state[id].Fields["rr"]) != 0 && !isJSONNull(state[id].Fields["rr"]):
				role = "repeat template"
			case roles[parent] == "heading" || len(jsonIDs(state[id].Fields["agr"])) != 0:
				role = "heading task"
			case parent == project:
				role = "direct task"
			}
			roles[id] = role
			parents = append(parents, id)
		}
	}
	delete(roles, project)
	return roles
}

func TestProjectCancellationDiscovery(t *testing.T) {
	item := func(index, action int, id, fields string) wireItem {
		return wireItem{ServerIndex: index, Action: action, UUID: id, Kind: "Task7", Payload: rawObject(t, fields)}
	}
	items := []wireItem{
		item(0, 0, "p", `{"tp":1,"ss":0,"tt":"Private project"}`),
		item(1, 0, "h", `{"tp":2,"ss":0,"pr":["p"]}`),
		item(1, 0, "d", `{"tp":0,"ss":0,"pr":["p"]}`),
		item(2, 0, "a", `{"tp":0,"ss":0,"agr":["h"],"pr":["p"]}`),
		item(2, 0, "b", `{"tp":0,"ss":3,"pr":["p"]}`),
		item(3, 1, "p", `{"ss":2,"md":100,"sp":100}`),
		item(3, 1, "h", `{"ss":2}`),
		item(3, 1, "d", `{"ss":2}`),
		item(3, 1, "a", `{"ss":2}`),
	}
	results := findProjectCancellations(items)
	if len(results) != 1 || results[0].SlotItems != 4 {
		t.Fatalf("expected one cancellation slot with four writes: %+v", results)
	}
	event := results[0]
	for _, key := range []string{"heading open -> canceled", "direct task open -> canceled", "heading task open -> canceled", "direct task completed -> completed"} {
		if event.Transitions[key] != 1 {
			t.Errorf("unexpected count for %s: %v", key, event.Transitions)
		}
	}
	raw, err := json.Marshal(event)
	if err != nil || strings.Contains(string(raw), "Private project") {
		t.Fatal("unexpected private data in the report")
	}
}

func projectCancellationState(item *foldedEntity) string {
	if item == nil {
		return "missing"
	}
	if string(item.Fields["tr"]) == "true" {
		return "trashed"
	}
	switch string(item.Fields["ss"]) {
	case "0":
		return "open"
	case "2":
		return "canceled"
	case "3":
		return "completed"
	default:
		return "unknown"
	}
}
