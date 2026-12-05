package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"
)

func buildTaskCancellationCapture(items []wireItem, uuid string) (captureFixture, error) {
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		status, ok := jsonInt(item.Payload["ss"])
		if (uuid != "" && item.UUID != uuid) || item.Action != 1 || (item.Kind != "Task6" && item.Kind != "Task7") || !ok || status != 2 {
			continue
		}
		start, end := i, i+1
		for start > 0 && items[start-1].ServerIndex == item.ServerIndex {
			start--
		}
		for end < len(items) && items[end].ServerIndex == item.ServerIndex {
			end++
		}
		prior := foldHistory(items[:start])[item.UUID]
		if prior == nil || !hasKindPrefix(prior, "Task") {
			continue
		}
		taskType, hasType := jsonInt(prior.Fields["tp"])
		priorStatus, hasStatus := jsonInt(prior.Fields["ss"])
		rule := prior.Fields["rr"]
		if !hasType || taskType != 0 || !hasStatus || priorStatus != 0 || string(prior.Fields["tr"]) == "true" ||
			(len(rule) != 0 && !isJSONNull(rule)) || len(jsonIDs(prior.Fields["rt"])) != 0 {
			continue
		}
		fixture := captureFixture{Redacted: []string{}}
		fields := maps.Clone(item.Payload)
		if title, ok := jsonString(fields["tt"]); ok && isSeedTitle(title) {
			// Discovery can select any sandbox task, including one with a seed-like title.
			fields["tt"] = json.RawMessage(`"<redacted title>"`)
		}
		payload, err := sanitizeCapturePayload(fields, "items[0].p", func(string) bool { return false }, &fixture.Redacted)
		if err != nil {
			return captureFixture{}, fmt.Errorf("sanitize cancellation payload: %w", err)
		}
		alias := generateUUID()
		fixture.Objects = []captureObject{{UUID: alias, Role: "canceled to-do"}}
		fixture.Items = []captureItem{{
			Index: item.ServerIndex, SlotItems: end - start, UUID: alias,
			Role: "canceled to-do", Action: item.Action, Kind: item.Kind, Payload: payload,
		}}
		return fixture, nil
	}
	return captureFixture{}, fmt.Errorf("no matching cancellation of an open regular to-do found in sandbox history")
}

func TestTaskCancellationCapture(t *testing.T) {
	const uuid = "sandbox-task"
	fields := func(values map[string]string) map[string]json.RawMessage {
		out := make(map[string]json.RawMessage, len(values))
		for key, value := range values {
			out[key] = json.RawMessage(value)
		}
		return out
	}
	initial := wireItem{UUID: uuid, Kind: "Task7", ServerIndex: 4, Payload: fields(map[string]string{
		"tp": "0", "ss": "0", "tt": `"private title"`, "rr": "null", "rt": "[]",
	})}
	changed := wireItem{UUID: uuid, Kind: "Task7", Action: 1, ServerIndex: 6, Payload: fields(map[string]string{
		"ss": "2", "sp": "1796450011.25", "md": "1796450011.75", "nt": `"private note"`, "tt": `"SEED private title"`,
	})}
	other := wireItem{UUID: "unrelated-id", Kind: "Task7", Action: 1, ServerIndex: 6, Payload: fields(map[string]string{
		"tt": `"private unrelated title"`,
	})}
	fixture, err := buildTaskCancellationCapture([]wireItem{initial, other, changed}, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if len(fixture.Objects) != 1 || len(fixture.Items) != 1 || fixture.Items[0].Index != 6 ||
		fixture.Items[0].SlotItems != 2 || fixture.Items[0].Kind != "Task7" || fixture.Items[0].Action != 1 ||
		fixture.Items[0].UUID != fixture.Objects[0].UUID {
		t.Fatalf("incorrectly selected capture: %+v", fixture)
	}
	payload := string(fixture.Items[0].Payload)
	if !strings.Contains(payload, `"sp":1796450011.25`) || !strings.Contains(payload, `"ss":2`) ||
		len(fixture.Redacted) != 2 {
		t.Fatalf("incorrect payload or redactions: %s (%v)", payload, fixture.Redacted)
	}
	serialized, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{uuid, other.UUID, "private"} {
		if strings.Contains(string(serialized), value) {
			t.Errorf("capture contains unsanitized value %q", value)
		}
	}
	if discovered, err := buildTaskCancellationCapture([]wireItem{initial, other, changed}, ""); err != nil ||
		len(discovered.Items) != 1 || discovered.Items[0].Index != changed.ServerIndex {
		t.Fatalf("failed to discover the cancellation without a task ID: %v", err)
	}

	t.Run("requires an open regular task before the selected write", func(t *testing.T) {
		for _, prior := range []map[string]string{
			{"tp": "1", "ss": "0"}, {"tp": "0", "ss": "3"},
			{"tp": "0", "ss": "0", "tr": "true"}, {"tp": "0", "ss": "0", "rr": `{}`},
			{"tp": "0", "ss": "0", "rt": `["template"]`},
		} {
			initial.Payload = fields(prior)
			if _, err := buildTaskCancellationCapture([]wireItem{initial, changed}, uuid); err == nil {
				t.Errorf("accepted cancellation of unsuitable prior task: %v", prior)
			}
		}
	})
}
