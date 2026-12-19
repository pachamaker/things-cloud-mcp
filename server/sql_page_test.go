package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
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
	for _, limit := range []int{1, 100} {
		counter := &countingPageDB{DB: db}
		for _, q := range []readQuery{{Tool: "things_list_all_tasks"}, {Tool: "things_search_tasks", Filters: map[string]string{"query": "тест"}}} {
			counter.calls = 0
			items, _, total, err := taskWindow(context.Background(), counter, q, ownerToday(), pageOptions{Limit: limit, Offset: 1})
			if err != nil || len(items) != limit || counter.calls != 4 {
				t.Fatalf("tool=%s limit=%d queries=%d rows=%d err=%v", q.Tool, limit, counter.calls, len(items), err)
			}
			if q.Tool == "things_search_tasks" && (total != 10000 || items[0].UUID != "item00002") {
				t.Fatalf("incorrect Unicode search page, total=%d", total)
			}
		}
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
 ('closed','тест',3,1,NULL,NULL,?,NULL),('canceled','',2,1,NULL,NULL,NULL,NULL);
 UPDATE tasks SET start_bucket=1,note='Тест',recurrence_ids='["template"]' WHERE uuid='arrived';
 UPDATE tasks SET title='Heading' WHERE uuid='heading';
 INSERT INTO tags(uuid,title) VALUES('tag1','one'),('tag2','two');
 INSERT INTO task_tags(task_uuid,tag_uuid) VALUES('arrived','tag2'),('arrived','tag1');`, today.AddDays(1).Wire(), today.Wire(), today.Wire(), today.Wire())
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
			want, heads, err := readTaskSelection(r, q, today)
			if err != nil {
				t.Fatal(err)
			}
			got, _, total, err := taskWindow(context.Background(), db, q, today, pageOptions{Limit: 100})
			if err != nil || total != len(want) || len(got) != total {
				t.Fatalf("total=%d len=%d want=%d err=%v", total, len(got), len(want), err)
			}
			if expected := summarizeTasks(want, heads, q.Tool, today); !reflect.DeepEqual(got, expected) {
				t.Fatalf("summaries differ: got %+v want %+v", got, expected)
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
	_, _, _, err = taskWindow(ctx, db, readQuery{Tool: "things_list_all_tasks"}, ownerToday(), pageOptions{Limit: 1})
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
 ('h',2,'p','A'||char(0)||'B','invalid'),('big',2,'huge',printf('%30000s','x'),NULL);
 INSERT INTO tasks(uuid,type,heading_uuid,title) VALUES('child',0,'h','Child')`)
	if err != nil {
		t.Fatal(err)
	}
	var p readPage[taskSummaryOutput]
	readJSON(t, registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": "p"}), &p)
	if p.Headings == nil || len(*p.Headings) != 1 || (*p.Headings)[0].Title != "A\x00B" {
		t.Fatalf("expected full heading including NUL, got %+v", p.Headings)
	}
	if len(p.Items) != 1 || p.Items[0].HeadingTitle != "A\x00B" {
		t.Fatalf("unexpected heading on task: %+v", p.Items)
	}
	res := registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": "huge"})
	var failure struct{ Error struct{ Code, Field string } }
	readJSON(t, res, &failure)
	if !res.IsError || failure.Error.Code != "item_too_large" || failure.Error.Field != "headings" {
		t.Fatalf("unexpected result: %v", failure)
	}
}

func TestKI19SearchWorkLimit(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "match")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check := func(query, code string) {
		t.Helper()
		res := registeredRead(t, "things_search_tasks", map[string]any{"query": query, "limit": 1})
		var result struct {
			Error struct{ Code string }
			Total *int
		}
		readJSON(t, res, &result)
		if !res.IsError || result.Error.Code != code || result.Total != nil {
			t.Fatalf("expected %s without a partial total, got %+v", code, result)
		}
	}
	check(strings.Repeat("x", 4097), "invalid_arguments")
	for _, stmt := range []string{
		`INSERT INTO tasks(uuid,note) VALUES('huge',zeroblob(16777217))`,
		`DELETE FROM tasks WHERE uuid='huge'; WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<20000)
 INSERT INTO tasks(uuid,title) SELECT printf('row%05d',i),'match' FROM n`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
		check("match", "search_budget_exceeded")
	}
}

type countingPageDB struct {
	*sql.DB
	calls int
}

func (db *countingPageDB) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	db.calls++
	return db.DB.QueryContext(ctx, q, args...)
}
func (db *countingPageDB) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	db.calls++
	return db.DB.QueryRowContext(ctx, q, args...)
}

func TestKI19CollectionAdmission(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, _ := mcpListAllTasks(ctx, readRequest(nil))
	if !res.IsError || len(collectionSlots) != 0 {
		t.Fatal("canceled request retained a slot")
	}
	for range cap(collectionSlots) {
		collectionSlots <- struct{}{}
		defer func() { <-collectionSlots }()
	}
	res, _ = mcpListAllTasks(context.Background(), readRequest(nil))
	var result struct{ Error struct{ Code string } }
	readJSON(t, res, &result)
	if !res.IsError || result.Error.Code != "read_busy" {
		t.Fatal("expected read_busy before sync")
	}
}

func TestKI19CancelWaitingCollection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		useReadFixture(t, 1)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		mirror.mu.Lock()
		done := make(chan bool, 1)
		go func() {
			res, _ := mcpListAllTasks(ctx, readRequest(nil))
			done <- res.IsError
		}()
		synctest.Wait()
		if len(collectionSlots) != 1 {
			t.Error("expected a waiting collection")
		}
		cancel()
		synctest.Wait()
		if len(collectionSlots) != 0 {
			t.Error("canceled collection retained its slot while waiting for sync")
		}
		mirror.mu.Unlock()
		if !<-done || mirror.inner.(*fakeSyncer).calls != 0 {
			t.Fatal("canceled collection started sync or returned success")
		}
	})
}
