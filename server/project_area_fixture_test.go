package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestNativeProjectAreaMoveFixture(t *testing.T) {
	raw, err := os.ReadFile("../testdata/captures/project-area-move-2026-12-02.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx captureFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	if len(fx.Items) != 2 || len(fx.Objects) != 3 {
		t.Fatal("expected project creation and one move between the two captured Areas")
	}
	create, move := fx.Items[0], fx.Items[1]
	if create.UUID != move.UUID || move.Kind != "Task7" || move.Action != 1 || move.SlotItems != 1 {
		t.Fatal("native move must update only the same project in a single Task7 commit")
	}
	var before, after map[string]json.RawMessage
	if err := json.Unmarshal(create.Payload, &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(move.Payload, &after); err != nil {
		t.Fatal(err)
	}
	if tp, ok := jsonInt(before["tp"]); !ok || tp != 1 ||
		!slices.Equal(sortedKeys(after), []string{"ar", "ix", "md"}) {
		t.Fatal("unexpected project type or native move fields")
	}
	from, to := jsonIDs(before["ar"]), jsonIDs(after["ar"])
	fromIndex, fromOK := jsonInt(before["ix"])
	toIndex, toOK := jsonInt(after["ix"])
	if len(from) != 1 || len(to) != 1 || from[0] == to[0] || !fromOK || !toOK || fromIndex == toIndex || toIndex >= 0 {
		t.Fatal("capture must preserve the Area transition and signed position change")
	}
}
