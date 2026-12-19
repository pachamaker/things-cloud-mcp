package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
)

func TestKI19BoundedHydration(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// A deliberately undecodable off-page detail detects full materialization.
	_, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<10000)
 INSERT INTO tasks(uuid,title,"index",recurrence_ids) SELECT printf('item%05d',i),'Тест',i,CASE WHEN i=9999 THEN 'invalid' END FROM n`)
	if err != nil {
		t.Fatal(err)
	}
	var page readPage[taskSummaryOutput]
	readJSON(t, registeredRead(t, "things_list_all_tasks", map[string]any{"limit": 3}), &page)
	if page.Total != 10001 || page.Returned != 3 || page.Items[2].UUID != "item00002" {
		t.Fatalf("total=%d returned=%d", page.Total, page.Returned)
	}
	for _, off := range []int{3, 10000, 10001} {
		var p readPage[taskSummaryOutput]
		readJSON(t, registeredRead(t, "things_list_all_tasks", map[string]any{"limit": 3, "offset": off, "revision": page.Revision}), &p)
		if p.Total != 10001 || p.Returned != min(3, 10001-off) || (p.Returned > 0 && p.Items[0].UUID != fmt.Sprintf("item%05d", off)) {
			t.Fatalf("bad offset %d", off)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := mcpListAllTasks(ctx, readRequest(nil))
	if err == nil && !res.IsError {
		t.Fatal("canceled request succeeded")
	}
}

func TestKI19SQLiteMatchesReadModel(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	today := ownerToday()
	_, err = db.Exec(`INSERT INTO tasks(uuid,type,project_uuid,heading_uuid,in_trash) VALUES
 ('project',1,NULL,NULL,0),('heading',2,'project',NULL,0),('direct',0,'project',NULL,0),
 ('under',0,NULL,'heading',0),('both',0,'project','heading',0),
 ('trash',1,NULL,NULL,1),('hidden',2,'trash',NULL,0),('nested',0,NULL,'hidden',0);
 INSERT INTO tasks(uuid,title,status,schedule,scheduled_date,deadline_date,completion_date,area_uuid) VALUES
 ('later','ТЕСТ',0,2,?,NULL,NULL,'area'),('sentinel','',0,2,64092211200,NULL,NULL,NULL),
 ('arrived','',0,2,?,NULL,NULL,NULL),('due','',0,0,NULL,?,NULL,NULL),
 ('closed','тест',3,1,NULL,NULL,?,NULL),('canceled','',2,1,NULL,NULL,NULL,NULL);`, today.AddDays(1).Wire(), today.Wire(), today.Wire(), today.Wire())
	if err != nil {
		t.Fatal(err)
	}
	r := readState()
	for _, tool := range []string{"all_tasks", "projects", "project_tasks", "area_tasks", "today", "upcoming", "inbox", "anytime", "someday", "completed", "search"} {
		t.Run(tool, func(t *testing.T) {
			q := readQuery{Tool: "things_list_" + tool, Filters: map[string]string{"project_uuid": "project", "area_uuid": "area", "query": "тест", "scope": "all"}}
			if tool == "search" {
				q.Tool = "things_search_tasks"
			}
			want, _, err := readTaskSelection(r, q, today)
			if err != nil {
				t.Fatal(err)
			}
			got, _, total, err := taskWindow(context.Background(), db, r, q, today, pageOptions{Limit: 100})
			if err != nil || total != len(want) || len(got) != total {
				t.Fatalf("total=%d len=%d want=%d err=%v", total, len(got), len(want), err)
			}
			for i, item := range want {
				if got[i].UUID != item.UUID {
					t.Fatalf("row %d: %s want %s", i, got[i].UUID, item.UUID)
				}
			}
		})
	}
}

func TestKI19CanceledSelectionReleasesConnection(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err = taskWindow(ctx, db, readModel{}, readQuery{Tool: "things_list_all_tasks"}, ownerToday(), pageOptions{Limit: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if db.Stats().InUse != 0 {
		t.Fatal("canceled query retained its connection")
	}
}

func TestKI19BoundProjectMetadata(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO tasks(uuid,type,project_uuid,title,recurrence_ids) VALUES
 ('h',2,'p','Visible','invalid'),('big',2,'huge',printf('%30000s','x'),NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	var p readPage[taskSummaryOutput]
	readJSON(t, registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": "p"}), &p)
	if p.Headings == nil || len(*p.Headings) != 1 || (*p.Headings)[0].Title != "Visible" {
		t.Fatal("heading metadata did not use a bounded projection")
	}
	res := registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": "huge"})
	var failure struct{ Error struct{ Code, Field string } }
	readJSON(t, res, &failure)
	if !res.IsError || failure.Error.Code != "item_too_large" || failure.Error.Field != "headings" {
		t.Fatalf("unexpected result: %v", failure)
	}
}
