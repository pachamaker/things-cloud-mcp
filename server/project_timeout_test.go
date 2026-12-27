package main

import (
	"database/sql"
	"testing"
)

// Exercise the actual MCP query deadline. Unrelated trash must not make
// even a one-item project page time out while resolving inherited trash.
func TestKI19ProjectPageWithLargeTrash(t *testing.T) {
	c := newKI28Cloud()
	c.addTask(ki28KeyA, "First")
	startKI28Server(t, c).mustConnect()
	db, err := sql.Open("sqlite", mirrorDB.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<20000)
 INSERT INTO tasks(uuid,in_trash,project_uuid) SELECT printf('r%d',i),i<=2000,'other' FROM n;
 INSERT INTO tasks(uuid,type,project_uuid,heading_uuid,title) VALUES
 ('p',1,NULL,NULL,'Project'),('h',2,'p',NULL,'Heading'),
 ('visible',0,'p','h','marker Visible'),('hidden-heading',2,'r1',NULL,'Hidden'),
 ('hidden-child',0,'p','hidden-heading','marker Hidden child'),
 ('hidden-parent',0,'r2','h','marker Hidden parent');`)
	if err != nil {
		t.Fatal(err)
	}
	for _, names := range []bool{false, true} {
		res := registeredRead(t, "things_list_project_tasks", map[string]any{"project_uuid": "p", "limit": 10, "include_names": names})
		if res.IsError {
			t.Errorf("project page failed: %+v", res.Content)
			continue
		}
		var page readPage[taskSummaryOutput]
		readJSON(t, res, &page)
		if page.Total != 1 || len(page.Items) != 1 || page.Items[0].UUID != "visible" ||
			page.Headings == nil || len(*page.Headings) != 1 || (*page.Headings)[0].UUID != "h" {
			t.Fatalf("unexpected page: %+v", page)
		}
		wantTitle := ""
		if names {
			wantTitle = "Project"
		}
		if got := page.Items[0].ProjectTitle; got != wantTitle {
			t.Errorf("project title = %q, want %q", got, wantTitle)
		}
	}

	search := registeredRead(t, "things_search_tasks", map[string]any{"query": "marker", "scope": "all", "limit": 10})
	if search.IsError {
		t.Fatalf("search failed: %+v", search.Content)
	}
	var results readPage[taskSummaryOutput]
	readJSON(t, search, &results)
	if results.Total != 1 || len(results.Items) != 1 || results.Items[0].UUID != "visible" {
		t.Fatalf("search must exclude matches under trashed parents and headings: %+v", results)
	}
}
