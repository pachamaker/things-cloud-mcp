package main

import (
	"database/sql"
	things "github.com/arthursoares/things-cloud-sdk"
	"slices"
	"strings"
	"testing"
)

func TestTaskNamesKI14(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO tasks(uuid,type,title,project_uuid,area_uuid) VALUES
 ('p',1,'Проект',NULL,'a'),('t',0,'Test','p',NULL),('child',0,'Child','t',NULL);
 INSERT INTO areas(uuid,title) VALUES('a','Работа');
 INSERT INTO tags(uuid,title) VALUES('b','Beta'),('a1','Альфа');
 INSERT INTO task_tags(task_uuid,tag_uuid) VALUES('t','b'),('t','a1');`)
	if err != nil {
		t.Fatal(err)
	}
	get := func(id string) taskOutput {
		var o taskOutput
		readJSON(t, registeredRead(t, "things_get_task", map[string]any{"uuid": id}), &o)
		return o
	}
	for _, size := range []int{1, 100} {
		counter := &countingPageDB{DB: db}
		rows := make([]taskSummaryOutput, size)
		for i := range rows {
			rows[i].ProjectID = "p"
		}
		n := newTaskNames()
		if err := n.load(t.Context(), counter, rows); err != nil || counter.calls != 1 || n.projects["p"] != "Проект" {
			t.Fatalf("size %d: %d queries, %v", size, counter.calls, err)
		}
	}
	o := get("t")
	if o.ProjectTitle != "Проект" || o.ProjectID != "p" || len(o.TagTitles) != 2 {
		t.Fatalf("missing names: %+v", o)
	}
	for i, id := range o.Tags {
		if o.TagTitles[i] != map[string]string{"a1": "Альфа", "b": "Beta"}[id] {
			t.Fatal("tag order changed")
		}
	}
	if p := get("p"); p.AreaTitle != "Работа" {
		t.Fatalf("area: %+v", p)
	}
	if child := get("child"); child.ProjectTitle != "" || child.ParentTaskID != "t" || child.ProjectID != "t" {
		t.Fatalf("parent: %+v", child)
	}
	var page readPage[taskSummaryOutput]
	list := func(args map[string]any) *readPage[taskSummaryOutput] {
		var v readPage[taskSummaryOutput]
		readJSON(t, registeredRead(t, "things_search_tasks", args), &v)
		return &v
	}
	if item := list(map[string]any{"query": "test"}).Items[0]; item.ProjectTitle != "" || len(item.TagTitles) != 0 {
		t.Fatal("compact default changed")
	}
	page = *list(map[string]any{"query": "test", "include_names": true})
	if item := page.Items[0]; item.ProjectTitle != "Проект" || !slices.Equal(item.TagTitles, []string{"Альфа", "Beta"}) {
		t.Fatalf("summary: %+v", item)
	}
	for _, args := range []map[string]any{{"query": "test", "include_names": "true"}, {"query": "test", "revision": page.Revision, "offset": 1}} {
		if !registeredRead(t, "things_search_tasks", args).IsError {
			t.Fatal("accepted invalid flag or mismatched revision")
		}
	}
	if _, err := db.Exec("UPDATE tags SET deleted=1 WHERE uuid='b'"); err != nil {
		t.Fatal(err)
	}
	if got := get("t"); len(got.Tags) == 2 && len(got.TagTitles) != 0 {
		t.Fatal("partial tag names")
	}
}

func TestTaskNamesYieldToOriginalText(t *testing.T) {
	o := taskOutput{Title: "keep", Note: strings.Repeat("x", maxReadBytes-500), ProjectTitle: strings.Repeat("y", 1024)}
	var got taskOutput
	readJSON(t, boundedTaskDetail(o, "rev"), &got)
	if got.Note != o.Note || got.ProjectTitle != "" {
		t.Fatal("names displaced note")
	}
}

func TestTaskNamesFallback(t *testing.T) {
	r := readModel{mirror: listMirror{{UUID: "p", Type: things.TaskTypeProject, Title: "Project"}}}
	out := []taskSummaryOutput{{taskOutput: taskOutput{ProjectID: "p", Tags: []string{"missing"}}}}
	if err := resolveTaskNames(t.Context(), r, out); err != nil || out[0].ProjectTitle != "Project" || out[0].TagTitles != nil {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestTaskNamesByteLimitedWalk(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	name := strings.Repeat("Я", 500)
	_, err = db.Exec(`INSERT INTO tasks(uuid,type,title) VALUES('p',1,?);
 WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<60)
 INSERT INTO tasks(uuid,title,project_uuid) SELECT printf('row%03d',i),'walk','p' FROM n`, name)
	if err != nil {
		t.Fatal(err)
	}
	args := map[string]any{"include_names": true, "limit": 100, "query": "walk"}
	seen := map[string]bool{}
	for {
		var page readPage[taskSummaryOutput]
		readJSON(t, registeredRead(t, "things_search_tasks", args), &page)
		if page.Total != 60 || page.Returned == 0 {
			t.Fatal("missing tasks")
		}
		for _, item := range page.Items {
			if seen[item.UUID] || item.ProjectTitle != name {
				t.Fatal("duplicate task or missing project name")
			}
			seen[item.UUID] = true
		}
		if !page.HasMore {
			break
		}
		if page.PageLimitedBy == nil || *page.PageLimitedBy != "bytes" || page.NextOffset == nil || *page.NextOffset != len(seen) {
			t.Fatal("incorrect byte-limited continuation")
		}
		args["offset"], args["revision"] = *page.NextOffset, page.Revision
	}
	if len(seen) != 60 {
		t.Fatalf("received %d tasks", len(seen))
	}
}
