package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type projectAreaDiscovery struct {
	Task6      int                    `json:"task6_candidates"`
	Task7      int                    `json:"task7_candidates"`
	Fixture    *captureFixture        `json:"fixture,omitempty"`
	Companions []projectAreaCompanion `json:"companions,omitempty"`
}

type projectAreaCompanion struct {
	Role       string               `json:"role"`
	Kind       string               `json:"kind"`
	Action     int                  `json:"t"`
	Fields     []string             `json:"fields"`
	AreaChange *companionAreaChange `json:"area_change,omitempty"`
}

type companionAreaChange struct {
	Before        []string `json:"before"`
	After         []string `json:"after"`
	SameDirection bool     `json:"same_direction_as_selected"`
}

type projectAreaEvent struct {
	move, previous int
}

type observedAreaMove struct {
	project, source, destination string
	previous, move               *wireItem
}

// Find historical Area transitions without using object titles. The event kind
// alone cannot establish client provenance, even for Task7.
func discoverProjectAreaMoves(items []wireItem, event *projectAreaEvent) (projectAreaDiscovery, error) {
	var report projectAreaDiscovery
	var selected observedAreaMove
	areas := make(map[string]bool)
	type projectState struct {
		area string
		item *wireItem
	}
	projects := make(map[string]projectState)
	sizes := make(map[int]int)
	for i := range items {
		it := &items[i]
		sizes[it.ServerIndex]++
		if it.Kind == "Tombstone2" {
			id, _ := jsonString(it.Payload["dloid"])
			delete(areas, id)
			delete(projects, id)
			continue
		}
		if it.Action == 2 {
			delete(areas, it.UUID)
			delete(projects, it.UUID)
			continue
		}
		if strings.HasPrefix(it.Kind, "Area") && it.Action == 0 {
			areas[it.UUID] = true
			continue
		}
		if !strings.HasPrefix(it.Kind, "Task") {
			continue
		}
		state, exists := projects[it.UUID]
		if it.Action == 0 {
			delete(projects, it.UUID)
			tp, ok := jsonInt(it.Payload["tp"])
			if !ok || tp != 1 {
				continue
			}
			state, exists = projectState{}, true
		}
		if !exists {
			continue
		}
		if raw, ok := it.Payload["ar"]; ok {
			var next string
			if ids := jsonIDs(raw); len(ids) == 1 {
				next = ids[0]
			}
			if it.Action == 1 && state.item != nil && state.item.ServerIndex < it.ServerIndex &&
				next != state.area && areas[state.area] && areas[next] &&
				(it.Kind == "Task6" || it.Kind == "Task7") {
				if it.Kind == "Task7" {
					report.Task7++
				} else {
					report.Task6++
				}
				if (event == nil || (it.ServerIndex == event.move && state.item.ServerIndex == event.previous)) &&
					(selected.move == nil || selected.move.Kind != "Task7" || it.Kind == "Task7") {
					selected = observedAreaMove{it.UUID, state.area, next, state.item, it}
				}
			}
			state = projectState{next, it}
		}
		projects[it.UUID] = state
	}
	if selected.move == nil {
		if event != nil {
			return report, fmt.Errorf("no project Area move matches slot %d with preceding Area record %d", event.move, event.previous)
		}
		return report, nil
	}
	fx, err := anonymizeObservedAreaMove(selected, sizes)
	if err != nil {
		return report, err
	}
	report.Fixture = &fx
	report.Companions = projectAreaMoveCompanions(items, selected)
	return report, nil
}

func projectAreaMoveCompanions(items []wireItem, selected observedAreaMove) []projectAreaCompanion {
	var slot []wireItem
	var prefix []wireItem
	for _, item := range items {
		if item.ServerIndex < selected.move.ServerIndex {
			prefix = append(prefix, item)
		}
		if item.ServerIndex == selected.move.ServerIndex && item.UUID != selected.project {
			slot = append(slot, item)
		}
	}
	if len(slot) == 0 {
		return nil
	}
	before := foldHistory(prefix)
	areaLabels := map[string]string{selected.source: "source Area", selected.destination: "destination Area"}
	otherCount := 0
	labels := func(ids []string) []string {
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			if areaLabels[id] == "" {
				otherCount++
				areaLabels[id] = fmt.Sprintf("other Area %d", otherCount)
			}
			out = append(out, areaLabels[id])
		}
		return out
	}
	var companions []projectAreaCompanion
	for _, item := range slot {
		role := "other object"
		switch item.UUID {
		case selected.source:
			role = "source Area"
		case selected.destination:
			role = "destination Area"
		default:
			if entity := before[item.UUID]; entity != nil {
				if hasKindPrefix(entity, "Area") {
					role = "other Area"
				} else if hasKindPrefix(entity, "Task") {
					tp, _ := jsonInt(entity.Fields["tp"])
					switch tp {
					case 0:
						role = "to-do"
					case 1:
						role = "other project"
					case 2:
						role = "heading"
					}
				}
			}
		}
		kind := item.Kind
		if !captureKey.MatchString(kind) {
			kind = "<redacted>"
		}
		companion := projectAreaCompanion{Role: role, Kind: kind, Action: item.Action, Fields: []string{}}
		for _, key := range sortedKeys(item.Payload) {
			if !captureKey.MatchString(key) {
				key = "<redacted key>"
			}
			companion.Fields = append(companion.Fields, key)
		}
		if raw, changed := item.Payload["ar"]; changed && role == "other project" {
			prior := jsonIDs(before[item.UUID].Fields["ar"])
			next := jsonIDs(raw)
			companion.AreaChange = &companionAreaChange{
				Before: labels(prior), After: labels(next),
				SameDirection: slices.Equal(prior, []string{selected.source}) && slices.Equal(next, []string{selected.destination}),
			}
		}
		companions = append(companions, companion)
	}
	return companions
}

func anonymizeObservedAreaMove(move observedAreaMove, sizes map[int]int) (captureFixture, error) {
	fx := captureFixture{
		Source:   "sandbox history discovery; client provenance unverified; IDs replaced",
		Redacted: []string{},
	}
	aliases := map[string]string{}
	for _, x := range []struct{ id, role string }{
		{move.project, "project"}, {move.source, "source Area"}, {move.destination, "destination Area"},
	} {
		alias := generateUUID()
		aliases[x.id] = alias
		fx.Objects = append(fx.Objects, captureObject{UUID: alias, Role: x.role})
	}
	for i, item := range []*wireItem{move.previous, move.move} {
		out := make(map[string]json.RawMessage)
		for j, key := range sortedKeys(item.Payload) {
			raw := item.Payload[key]
			switch key {
			case "ar":
				ids := jsonIDs(raw)
				if len(ids) != 1 || aliases[ids[0]] == "" {
					return captureFixture{}, fmt.Errorf("cannot anonymize the Area link")
				}
				encoded, err := json.Marshal([]string{aliases[ids[0]]})
				if err != nil {
					return captureFixture{}, err
				}
				out[key] = encoded
			case "tp", "ix", "md", "st", "sr", "tir", "dd", "sb", "tr", "ss":
				if _, numeric := jsonFloat(raw); numeric || isJSONNull(raw) || key == "tr" && (string(raw) == "true" || string(raw) == "false") {
					out[key] = raw
					continue
				}
				fallthrough
			default:
				if !captureKey.MatchString(key) {
					key = fmt.Sprintf("<redacted key %d>", j)
				}
				out[key] = json.RawMessage(`"<redacted>"`)
				fx.Redacted = append(fx.Redacted, fmt.Sprintf("items[%d].p.%s", i, key))
			}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return captureFixture{}, err
		}
		fx.Items = append(fx.Items, captureItem{
			Index: item.ServerIndex, SlotItems: sizes[item.ServerIndex], UUID: aliases[move.project],
			Role: "project", Action: item.Action, Kind: item.Kind, Payload: raw,
		})
	}
	return fx, nil
}

func TestProjectAreaDiscoveryAnonymizesHistoricalMove(t *testing.T) {
	items := projectAreaCaptureSeeds()
	report, err := discoverProjectAreaMoves(items, nil)
	if err != nil || report.Task7 != 1 || report.Task6 != 0 || report.Fixture == nil {
		t.Fatalf("want one Task7 move, got %+v, %v", report, err)
	}
	fx := report.Fixture
	if len(fx.Items) != 2 || fx.Items[1].SlotItems != 2 || fx.Items[0].UUID != fx.Items[1].UUID {
		t.Fatal("lost original event grouping or project continuity")
	}
	raw, err := json.Marshal(fx)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{areaMoveProjectID, areaMoveSourceID, areaMoveDestinationID, areaMoveProject, "private note"} {
		if strings.Contains(string(raw), private) {
			t.Fatal("historical fixture leaked source data")
		}
	}
	if len(report.Companions) != 1 || report.Companions[0].Role != "other object" ||
		report.Companions[0].Kind != "Task7" || len(report.Companions[0].Fields) != 1 ||
		report.Companions[0].Fields[0] != "tt" {
		t.Fatalf("unexpected same-slot metadata: %+v", report.Companions)
	}
	items[2].Payload["tp"] = json.RawMessage("0")
	nothing, err := discoverProjectAreaMoves(items, nil)
	if err != nil || nothing.Task7 != 0 || nothing.Fixture != nil {
		t.Fatalf("to-do move must not count: %+v, %v", nothing, err)
	}
}

func TestProjectAreaDiscoverySelectsExactMoveAndComparesCompanionRoute(t *testing.T) {
	items := projectAreaCaptureSeeds()[:4]
	companionID := generateUUID()
	creation := wireItem{ServerIndex: 2, Action: 0, Kind: "Task7", UUID: companionID,
		Payload: map[string]json.RawMessage{"tp": json.RawMessage("1"), "ar": json.RawMessage(fmt.Sprintf(`[%q]`, areaMoveSourceID))},
	}
	patch := wireItem{ServerIndex: 3, Action: 1, Kind: "Task7", UUID: companionID,
		Payload: map[string]json.RawMessage{"ar": json.RawMessage(fmt.Sprintf(`[%q]`, areaMoveDestinationID))},
	}
	items = append(append(append([]wireItem(nil), items[:2]...), creation), items[2:]...)
	items = append(items, patch)
	items[2].ServerIndex = 1
	r, err := discoverProjectAreaMoves(items, &projectAreaEvent{move: 3, previous: 2})
	if err != nil || len(r.Companions) != 1 {
		t.Fatalf("want selected event and one companion: %+v %v", r, err)
	}
	got := r.Companions[0].AreaChange
	if got == nil || !got.SameDirection || !slices.Equal(got.Before, []string{"source Area"}) ||
		!slices.Equal(got.After, []string{"destination Area"}) {
		t.Fatalf("unexpected companion Area route: %+v", got)
	}
}
