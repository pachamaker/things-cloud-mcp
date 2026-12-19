package main

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestOrdinaryCreateRecurrenceMarkers(t *testing.T) {
	c := newKI28Cloud()
	c.acceptCommits = true
	c.addTask(ki28KeyA, "control")
	startKI28Server(t, c).mustConnect()
	project, err := createProject("Synthetic", "", "anytime", "", "")
	if err != nil {
		t.Fatal(err)
	}
	heading, err := createHeading("Synthetic", project)
	if err != nil {
		t.Fatal(err)
	}
	task, err := createTask(CreateTaskRequest{Title: "Synthetic", When: "anytime"})
	if err != nil {
		t.Fatal(err)
	}
	for tp, id := range []string{task, project, heading} {
		var env struct {
			E string
			T int
			P map[string]json.RawMessage
		}
		var raw json.RawMessage
		c.mu.Lock()
		for _, slot := range c.histories[ki28KeyA] {
			if b, ok := slot[id]; ok {
				raw = b
			}
		}
		c.mu.Unlock()
		if err := json.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if env.E != "Task6" || env.T != 0 || len(env.P) != 34 || string(env.P["tp"]) != strconv.Itoa(tp) {
			t.Fatalf("unexpected create %d %s %d", tp, env.E, len(env.P))
		}
		for k, v := range map[string]string{"rr": "null", "rp": "null", "rt": "[]", "icsd": "null", "acrd": "null", "icc": "0", "lt": "false"} {
			if string(env.P[k]) != v {
				t.Fatal(k)
			}
		}
		item, err := mirrorState().Task(id)
		if err != nil || item == nil || int(item.Type) != tp || item.IsRepeatingTemplate() || item.IsRepeatingInstance() {
			t.Fatal("unexpected mirror result")
		}
		t.Logf("Task6 tp=%d: 34 keys; neutral markers; ordinary after SQLite replay", tp)
	}
	// ChecklistItem3 has its own lt:false default and never carries rr.
	if _, err := createChecklistItem("step", task); err != nil {
		t.Fatal(err)
	}
	// A later Task7 cancellation requires explicit neutral markers in history.
	if err := cancelTask(task); err != nil {
		t.Fatal(err)
	}
}

func TestRefuseRecurrenceBeforePost(t *testing.T) {
	c := newKI28Cloud()
	c.acceptCommits = true
	id := c.addTask(ki28KeyA, "ordinary")
	startKI28Server(t, c).mustConnect()
	h := *history
	for _, env := range []writeEnvelope{
		{id, 1, "Task6", map[string]any{"rr": nil}},
		{id, 1, "Task7", map[string]any{"rr": nil}},
		{id, 1, "Task6", map[string]any{"rr": map[string]any{}}},
		{id, 1, "Task6", map[string]any{"rt": []string{}}},
		{generateUUID(), 0, "ChecklistItem3", map[string]any{"lt": false, "rr": nil}},
		{generateUUID(), 0, "ChecklistItem3", map[string]any{"lt": true}},
		{generateUUID(), 0, "Area3", map[string]any{"rr": nil}},
		{generateUUID(), 0, "Task6", map[string]any{"rr": nil}},
		{generateUUID(), 0, "Task6", taskCreatePayload{Rt: []string{}}},
	} {
		if err := h.WriteAtAncestor(1, env); err == nil {
			t.Errorf("accepted %s action %d", env.kind, env.action)
		}
	}
	for _, replay := range []bool{false, true} {
		record := triageRecord{Items: map[string]json.RawMessage{id: json.RawMessage(`{"t":1,"e":"Task6","p":{"rr":null}}`)}}
		if err := submitTriageRecord(record, mirrorIdentity{key: ki28KeyA}, replay); err == nil || !strings.Contains(err.Error(), "recurrence") {
			t.Fatalf("replay=%v: %v", replay, err)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.commits != 0 {
		t.Errorf("got %d POSTs", c.commits)
	}
}

func TestOrdinaryCreateRejectsChangedEnvelope(t *testing.T) {
	rule := json.RawMessage(`{"fu":256}`)
	parent := generateUUID()
	date := int64(1)
	for name, change := range map[string]func(*ordinaryCreate){
		"rule":         func(p *ordinaryCreate) { p.Rr = &rule },
		"instance":     func(p *ordinaryCreate) { p.Rt = []string{parent} },
		"null rt":      func(p *ordinaryCreate) { p.Rt = nil },
		"rp":           func(p *ordinaryCreate) { p.Rp = &parent },
		"icsd":         func(p *ordinaryCreate) { p.Icsd = &date },
		"acrd":         func(p *ordinaryCreate) { p.Acrd = &date },
		"icc":          func(p *ordinaryCreate) { p.Icc = 1 },
		"lt":           func(p *ordinaryCreate) { p.Lt = true },
		"unknown type": func(p *ordinaryCreate) { p.Tp = 3 },
	} {
		t.Run(name, func(t *testing.T) {
			env := headingCreateEnvelope("ordinary", parent)
			p := env.payload.(ordinaryCreate)
			change(&p)
			env.payload = p
			if _, err := json.Marshal(env); err == nil {
				t.Fatal("accepted changed markers")
			}
		})
	}
	env := headingCreateEnvelope("ordinary", parent)
	for _, changed := range []writeEnvelope{
		{parent, 0, "Task6", env.payload},
		{env.id, 1, "Task6", env.payload},
		{env.id, 0, "Task7", env.payload},
		{env.id, 0, "Task6", map[string]any{}},
	} {
		if _, err := json.Marshal(changed); err == nil {
			t.Fatal("accepted changed envelope")
		}
	}
}
