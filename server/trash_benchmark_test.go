package main

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/arthursoares/things-cloud-sdk/sync"
	"github.com/pachamaker/things-cloud-mcp/domain/civil"
)

// Hold the number of linked tasks constant while varying the trash roots.
func BenchmarkKI19Trash(b *testing.B) {
	const tasks = 15000
	day, _ := civil.Parse("2026-12-27")
	path := filepath.Join(b.TempDir(), "mirror.db")
	mirror, err := sync.Open(path, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer mirror.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO tasks(uuid,type,title,project_uuid) VALUES ('p',1,'Project',NULL),('h',2,'Heading','p');
 WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<?)
 INSERT INTO tasks(uuid,project_uuid,heading_uuid,title)
 SELECT printf('task%05d',i),'p','h','marker' FROM n`, tasks)
	if err != nil {
		b.Fatal(err)
	}
	for _, trash := range []int{0, 1, 25, 2000} {
		if _, err := db.Exec(`UPDATE tasks SET in_trash=uuid IN
 (SELECT uuid FROM tasks WHERE type=0 ORDER BY uuid LIMIT ?)`, trash); err != nil {
			b.Fatal(err)
		}
		for _, q := range []readQuery{
			{Tool: "things_list_all_tasks"},
			{Tool: "things_list_project_tasks", Filters: map[string]string{"project_uuid": "p"}},
			{Tool: "things_search_tasks", Filters: map[string]string{"query": "marker", "scope": "all"}},
		} {
			b.Run(fmt.Sprintf("%s/trash=%d", q.Tool, trash), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					items, _, total, err := taskWindow(b.Context(), db, q, day, pageOptions{Limit: 10})
					if err != nil || total != tasks-trash || len(items) != 10 {
						b.Fatalf("total=%d page=%d err=%v", total, len(items), err)
					}
				}
			})
		}
	}
}
