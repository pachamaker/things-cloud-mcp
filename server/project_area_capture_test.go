package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const (
	areaMoveSource      = "SEED project move source area"
	areaMoveDestination = "SEED project move destination area"
	areaMoveProject     = "SEED project moved between areas"
)

var areaMoveSourceID, areaMoveDestinationID, areaMoveProjectID = generateUUID(), generateUUID(), generateUUID()

func projectAreaCaptureSeeds() []wireItem {
	item := func(slot, action int, id, kind, body string) wireItem {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &fields); err != nil {
			panic(err)
		}
		return wireItem{ServerIndex: slot, Action: action, UUID: id, Kind: kind, Payload: fields}
	}
	return []wireItem{
		item(0, 0, areaMoveSourceID, "Area3", fmt.Sprintf(`{"tt":%q}`, areaMoveSource)),
		item(1, 0, areaMoveDestinationID, "Area3", fmt.Sprintf(`{"tt":%q}`, areaMoveDestination)),
		item(2, 0, areaMoveProjectID, "Task7", fmt.Sprintf(`{"tt":%q,"tp":1,"ar":[%q],"nt":{"v":"private note"}}`, areaMoveProject, areaMoveSourceID)),
		item(3, 1, areaMoveProjectID, "Task7", fmt.Sprintf(`{"ar":[%q],"ix":5,"md":123}`, areaMoveDestinationID)),
		item(3, 1, "unrelated", "Task7", `{"tt":"unrelated private title"}`),
	}
}

func TestProjectAreaCapturePreservesMoveFieldsAndSlotSize(t *testing.T) {
	fx, err := buildProjectAreaCapture(projectAreaCaptureSeeds())
	if err != nil {
		t.Fatal(err)
	}
	if len(fx.Objects) != 3 || len(fx.Items) != 2 {
		t.Fatalf("want three roles and two project records, got %d and %d", len(fx.Objects), len(fx.Items))
	}
	move := fx.Items[1]
	if move.Index != 3 || move.SlotItems != 2 || move.Action != 1 || move.Kind != "Task7" ||
		string(move.Payload) != fmt.Sprintf(`{"ar":[%q],"ix":5,"md":123}`, areaMoveDestinationID) {
		t.Fatalf("move facts lost: %+v %s", move, move.Payload)
	}
	raw, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "unrelated") {
		t.Fatal("collector exported data outside the selected move")
	}
}

func TestProjectAreaCaptureAcceptsSourceAssignmentAfterCreation(t *testing.T) {
	items := projectAreaCaptureSeeds()
	items[2].Payload["ar"] = json.RawMessage(`[]`)
	source := wireItem{
		ServerIndex: 3, Action: 1, Kind: "Task7", UUID: areaMoveProjectID,
		Payload: map[string]json.RawMessage{"ar": json.RawMessage(fmt.Sprintf(`[%q]`, areaMoveSourceID))},
	}
	items[3].ServerIndex, items[4].ServerIndex = 4, 4
	items = append(append(append([]wireItem(nil), items[:3]...), source), items[3:]...)
	fx, err := buildProjectAreaCapture(items)
	if err != nil {
		t.Fatal(err)
	}
	if len(fx.Items) != 3 || fx.Items[1].Index != 3 || fx.Items[2].Index != 4 {
		t.Fatalf("source assignment was not retained: %+v", fx.Items)
	}
}

func TestProjectAreaCaptureRejectsCreationInDestinationWithoutMove(t *testing.T) {
	items := projectAreaCaptureSeeds()[:3]
	items[2].Payload["ar"] = json.RawMessage(fmt.Sprintf(`[%q]`, areaMoveDestinationID))
	if _, err := buildProjectAreaCapture(items); err == nil || !strings.Contains(err.Error(), "modify") {
		t.Fatalf("wanted missing-move error, got %v", err)
	}
}

// Capture only the explicitly named project and its observed source-to-target
// move. Other items in the same commit contribute to the count, never the payload.
func buildProjectAreaCapture(items []wireItem) (captureFixture, error) {
	live := foldHistory(items)
	var fx captureFixture
	ids := make(map[string]string)
	for _, seed := range []struct{ title, kind string }{
		{areaMoveSource, "Area"},
		{areaMoveDestination, "Area"},
		{areaMoveProject, "Task"},
	} {
		candidates := seedCandidates(live, seed.title, seed.kind, func(e *foldedEntity) bool {
			if seed.kind == "Area" {
				return true
			}
			tp, ok := jsonInt(e.Fields["tp"])
			return ok && tp == 1
		})
		if len(candidates) != 1 || !isBase58UUID(candidates[0].UUID) {
			return fx, fmt.Errorf("expected exactly one sandbox seed named %q with a valid identifier", seed.title)
		}
		id := candidates[0].UUID
		ids[seed.title] = id
		fx.Objects = append(fx.Objects, captureObject{UUID: id, Role: seed.title})
	}

	project, from, to := ids[areaMoveProject], ids[areaMoveSource], ids[areaMoveDestination]
	currentArea := func(payload map[string]json.RawMessage) string {
		if area := jsonIDs(payload["ar"]); len(area) == 1 {
			return area[0]
		}
		return ""
	}
	var create, source, moveSource, move *wireItem
	area := ""
	sizes := make(map[int]int)
	for i := range items {
		it := &items[i]
		sizes[it.ServerIndex]++
		if it.UUID != project {
			continue
		}
		switch it.Action {
		case 0:
			create, source, moveSource, move = it, nil, nil, nil
			area = currentArea(it.Payload)
			if area == from {
				source = it
			}
		case 1:
			if _, changed := it.Payload["ar"]; !changed {
				continue
			}
			next := currentArea(it.Payload)
			if area != from && next == from {
				source = it
			}
			if create != nil && source != nil && area == from && next == to {
				moveSource, move = source, it
			}
			area = next
		case 2:
			create, source, moveSource, move = nil, nil, nil, nil
			area = ""
		}
	}
	if create == nil || move == nil || move.ServerIndex <= create.ServerIndex || area != to {
		return fx, fmt.Errorf("need a project created or placed in the source Area and a separate modify moving it to the destination Area")
	}

	fx.Redacted = []string{}
	selected := []*wireItem{create}
	if moveSource != create {
		selected = append(selected, moveSource)
	}
	selected = append(selected, move)
	for i, it := range selected {
		payload, err := sanitizeCapturePayload(it.Payload, fmt.Sprintf("items[%d].p", i), func(id string) bool {
			return id == project || id == from || id == to
		}, &fx.Redacted)
		if err != nil {
			return captureFixture{}, err
		}
		fx.Items = append(fx.Items, captureItem{
			Index: it.ServerIndex, SlotItems: sizes[it.ServerIndex], UUID: it.UUID,
			Role: areaMoveProject, Action: it.Action, Kind: it.Kind, Payload: payload,
		})
	}
	return fx, nil
}
