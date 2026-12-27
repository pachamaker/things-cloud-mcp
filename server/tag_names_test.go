package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTagNamesKI12(t *testing.T) {
	c := newKI28Cloud()
	c.acceptCommits = true
	add := func(name string) string {
		id := generateUUID()
		c.histories[ki28KeyA] = append(c.histories[ki28KeyA], map[string]json.RawMessage{id: fmt.Appendf(nil, `{"t":0,"e":"Tag4","p":{"tt":%q,"ix":1}}`, name)})
		return id
	}
	a, b := add("Дом"), add("Mac, iOS")
	add("Work")
	add("WORK")
	startKI28Server(t, c).mustConnect()
	posts := func() int { c.mu.Lock(); defer c.mu.Unlock(); return c.commits }
	for _, v := range []any{nil, []any{}, []any{123}, "Дом", []string{" "}, []string{"Дом", "дом"}, []string{"Work"}, []string{"Дом", "Missing"}} {
		res, err := mcpCreateTask(t.Context(), readRequest(map[string]any{"title": "Test", "tag_names": v}))
		if err != nil || !res.IsError || posts() != 0 {
			t.Fatalf("invalid names accepted: %v", v)
		}
	}
	res, err := mcpCreateTask(t.Context(), readRequest(map[string]any{"title": "Test", "tag_names": []any{"до"}}))
	if msg := toolErrorText(t, res, err); !strings.Contains(msg, "Дом") {
		t.Fatalf("missing suggestion: %s", msg)
	}
	res, err = mcpCreateTask(t.Context(), readRequest(map[string]any{"title": "Test", "tag_names": []any{"дОМ", "Mac, iOS"}}))
	if err != nil || res.IsError {
		t.Fatalf("create failed: %v %v", res.Content, err)
	}
	var created map[string]string
	readJSON(t, res, &created)
	id := created["uuid"]
	get := func() taskOutput {
		var o taskOutput
		readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": id}), &o)
		return o
	}
	if o := get(); len(o.Tags) != 2 || !slices.Contains(o.Tags, a) || !slices.Contains(o.Tags, b) {
		t.Fatalf("got %+v", o)
	}
	for _, args := range []map[string]any{
		{"uuid": id, "tag_names": []string{"Дом"}, "tags": b},
		{"uuid": id, "tag_names": []string{"Work"}, "title": "Changed"},
		{"uuid": id, "tag_names": []string{"Дом"}, "request_id": "guarded"},
	} {
		res, err = mcpEditTask(t.Context(), readRequest(args))
		if err != nil || !res.IsError || posts() != 1 {
			t.Fatal("unsafe edit accepted")
		}
	}
	res, err = mcpEditTask(t.Context(), readRequest(map[string]any{"uuid": id, "tag_names": []string{"дом"}}))
	if o := get(); err != nil || res.IsError || !slices.Equal(o.Tags, []string{a}) || o.Title != "Test" {
		t.Fatalf("named edit: %+v", o)
	}
	res, err = mcpEditTask(t.Context(), readRequest(map[string]any{"uuid": id, "tags": b}))
	if err != nil || res.IsError || !slices.Equal(get().Tags, []string{b}) {
		t.Fatal("legacy UUID edit failed")
	}
	res, err = mcpCreateArea(t.Context(), readRequest(map[string]any{"title": "Demo", "tag_names": []string{"дом"}}))
	if err != nil || res.IsError || posts() != 4 {
		t.Fatal("area creation failed")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	slots := c.histories[ki28KeyA]
	for _, raw := range slots[len(slots)-1] {
		var env struct{ P struct{ Tg []string } }
		if err := json.Unmarshal(raw, &env); err != nil || !slices.Equal(env.P.Tg, []string{a}) {
			t.Fatal("wrong area tags")
		}
	}
}

func TestTagNamesConcurrentRename(t *testing.T) {
	c := newKI28Cloud()
	c.acceptCommits = true
	id := c.addTask(ki28KeyA, "Original")
	tag := generateUUID()
	c.histories[ki28KeyA] = append(c.histories[ki28KeyA], map[string]json.RawMessage{tag: json.RawMessage(`{"t":0,"e":"Tag4","p":{"tt":"Old"}}`)})
	startKI28Server(t, c).mustConnect()
	c.update(func(c *ki28Cloud) {
		c.beforeCommit = func() {
			c.histories[ki28KeyA] = append(c.histories[ki28KeyA], map[string]json.RawMessage{tag: json.RawMessage(`{"t":1,"e":"Tag4","p":{"tt":"New"}}`)})
			c.beforeCommit = nil
		}
	})
	for _, want := range []string{"conflict", "unknown tag"} {
		res, err := mcpEditTask(t.Context(), readRequest(map[string]any{"uuid": id, "tag_names": []string{"Old"}}))
		if msg := toolErrorText(t, res, err); !strings.Contains(msg, want) {
			t.Fatalf("expected %s: %s", want, msg)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.commits != 1 || len(c.histories[ki28KeyA]) != 3 {
		t.Fatal("stale tag assignment applied or retried")
	}
}
