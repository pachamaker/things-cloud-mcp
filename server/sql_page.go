package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/pachamaker/things-cloud-mcp/domain/civil"
)

// The sync gate pins the SDK mirror and cursor through selection and hydration.
// Use a read-only connection to the pinned SDK schema; never mutate its tables.
// UNION deduplicates ancestors even in a malformed cyclic hierarchy.
// Materialize parent links once per statement so SQLite can index parent
// instead of scanning all non-deleted tasks for each hidden ancestor.
const hiddenTasks = `WITH RECURSIVE links(parent,child) AS MATERIALIZED (
 SELECT project_uuid,uuid FROM tasks WHERE deleted=0 AND project_uuid IS NOT NULL
 UNION ALL SELECT heading_uuid,uuid FROM tasks WHERE deleted=0 AND heading_uuid IS NOT NULL
), hidden(uuid) AS (
 SELECT uuid FROM tasks WHERE deleted=0 AND in_trash=1
 UNION SELECT l.child FROM hidden h JOIN links l ON l.parent=h.uuid
) `

const (
	maxSearchRows  = 20_000
	maxSearchBytes = 16 << 20
	maxQueryBytes  = 4096
)

var errSearchBudget = errors.New("search exceeds 20000 candidates or 16 MiB of text; narrow scope or use a filtered list")

type pageDB interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func taskWindow(ctx context.Context, db pageDB, q readQuery, today civil.Date, p pageOptions) ([]taskSummaryOutput, []*things.Task, int, error) {
	var headings []*things.Task
	var args []any
	var err error
	from := " FROM tasks t"
	order := `t."index",t.uuid`
	kind := 0
	status := "t.status NOT IN (2,3)"
	filter := "1"
	// Day fields are midnight UTC and years >=4000 represent never (KI-04).
	const start = `(CASE WHEN t.scheduled_date<64060588800 THEN t.scheduled_date END)`
	switch q.Tool {
	case "things_list_all_tasks":
	case "things_list_projects":
		kind = 1
	case "things_list_area_tasks":
		filter = "t.area_uuid=?"
		args = append(args, q.Filters["area_uuid"])
	case "things_list_inbox":
		filter = "t.schedule=0"
	case "things_list_anytime":
		filter = "t.schedule=1"
	case "things_list_someday":
		filter = "t.schedule=2 AND " + start + " IS NULL"
	case "things_list_upcoming":
		filter = "t.schedule=2 AND " + start + ">=?"
		args = append(args, today.AddDays(1).Wire())
		order = "t.scheduled_date," + order
	case "things_list_today":
		filter = "((t.schedule IN (1,2) AND " + start + "<?) OR (" + start + " IS NULL AND t.deadline_date<? AND t.deadline_suppression_date IS NULL))"
		tomorrow := today.AddDays(1).Wire()
		args = append(args, tomorrow, tomorrow)
		order = "(t.start_bucket=1),t.today_index," + order
	case "things_list_completed":
		status = "t.status=3 AND t.completion_date IS NOT NULL"
		order = "t.completion_date DESC,t.uuid"
		for _, bound := range []struct{ name, op string }{{"completed_after", ">="}, {"completed_before", "<"}} {
			if raw := q.Filters[bound.name]; raw != "" {
				date, e := time.Parse(time.RFC3339Nano, raw)
				if e != nil {
					return nil, nil, 0, e
				}
				second := date.Unix()
				if date.Nanosecond() != 0 {
					second++
				}
				filter += " AND t.completion_date" + bound.op + "?"
				args = append(args, second)
			}
		}
	case "things_list_project_tasks":
		id := q.Filters["project_uuid"]
		headings, err = projectMetadata(ctx, db, id)
		if err != nil {
			return nil, nil, 0, err
		}
		from += " LEFT JOIN tasks h ON h.uuid=t.heading_uuid AND h.type=2 AND h.deleted=0 AND h.project_uuid=?"
		filter = "(t.project_uuid=? OR h.uuid IS NOT NULL)"
		args = append(args, id, id)
		order = `(h.uuid IS NOT NULL),h."index",h.uuid,` + order
	case "things_search_tasks":
		switch q.Filters["scope"] {
		case "completed":
			status = "t.status=3"
		case "all":
			status = "t.status!=2"
		}
		order = "t.uuid"
	default:
		return nil, nil, 0, fmt.Errorf("unknown task collection")
	}
	from += ` WHERE t.deleted=0 AND t.in_trash=0 AND COALESCE(t.recurrence_rule,'')='' AND t.uuid NOT IN (SELECT uuid FROM hidden) AND ` + status + " AND " + filter + " AND t.type=?"
	args = append(args, kind)
	var total int
	search := q.Tool == "things_search_tasks"
	fields := "t.uuid"
	if search {
		// SQLite lower() is ASCII-only. Stream the searchable columns to preserve
		// Go's Unicode matching without materializing task details or tags.
		// Check byte lengths in SQLite before transferring even one large note.
		// The gate pins this exact selection until both reads are complete.
		var count, size int64
		budget := hiddenTasks + `SELECT count(*),coalesce(sum(n),0) FROM (
			SELECT coalesce(octet_length(t.title),0)+coalesce(octet_length(t.note),0) AS n` + from + " LIMIT ?)"
		if err := db.QueryRowContext(ctx, budget, append(args, maxSearchRows+1)...).Scan(&count, &size); err != nil {
			return nil, nil, 0, err
		}
		if count > maxSearchRows || size > maxSearchBytes {
			return nil, nil, 0, errSearchBudget
		}
		fields += ",t.title,COALESCE(t.note,'')"
	} else {
		if err = db.QueryRowContext(ctx, hiddenTasks+"SELECT count(*)"+from, args...).Scan(&total); err != nil {
			return nil, nil, 0, err
		}
		order += " LIMIT ? OFFSET ?"
		args = append(args, p.Limit, p.Offset)
	}
	rows, err := db.QueryContext(ctx, hiddenTasks+"SELECT "+fields+from+" ORDER BY "+order, args...)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()
	ids := make([]string, 0, p.Limit)
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, nil, 0, err
		}
		var id string
		if search {
			var title, note string
			if err = rows.Scan(&id, &title, &note); err != nil {
				return nil, nil, 0, err
			}
			needle := q.Filters["query"]
			if !strings.Contains(strings.ToLower(title), needle) && !strings.Contains(strings.ToLower(note), needle) {
				continue
			}
			total++
			if total <= p.Offset || len(ids) >= p.Limit {
				continue
			}
		} else if err = rows.Scan(&id); err != nil {
			return nil, nil, 0, err
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, 0, err
	}
	out, err := pageSummaries(ctx, db, ids, headings, q.Tool, today)
	return out, headings, total, err
}

// Read only summary fields in page order. JSON array keys preserve the SQL
// selection order. A separate batch for tags avoids repeating long titles.
func pageSummaries(ctx context.Context, db pageDB, ids []string, headings []*things.Task, tool string, today civil.Date) ([]taskSummaryOutput, error) {
	if len(ids) == 0 {
		return []taskSummaryOutput{}, nil
	}
	keys, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT t.uuid,t.type,coalesce(substr(CAST(t.title AS BLOB),1,?), ''),t.status,t.schedule,t."index",
		t.start_bucket,t.scheduled_date,t.deadline_date,t.completion_date,t.deadline_suppression_date,
		coalesce(t.area_uuid,''),coalesce(t.project_uuid,''),coalesce(t.heading_uuid,''),coalesce(t.recurrence_ids,''),
		coalesce(octet_length(t.note),0)>0
		FROM json_each(?) j CROSS JOIN tasks t ON t.uuid=j.value ORDER BY j.key`, maxReadBytes+1, string(keys))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]*things.Task, 0, len(ids))
	hasNote := make([]bool, len(ids))
	for rows.Next() {
		t := new(things.Task)
		var start, deadline, completed, suppressed sql.NullInt64
		var area, project, heading, recurrence string
		if err := rows.Scan(&t.UUID, &t.Type, &t.Title, &t.Status, &t.Schedule, &t.Index, &t.StartBucket, &start, &deadline, &completed, &suppressed, &area, &project, &heading, &recurrence, &hasNote[len(tasks)]); err != nil {
			return nil, err
		}
		t.ScheduledDate, t.DeadlineDate = pageTime(start), pageTime(deadline)
		t.CompletionDate, t.DeadlineSuppressionDate = pageTime(completed), pageTime(suppressed)
		if area != "" {
			t.AreaIDs = []string{area}
		}
		if project != "" {
			t.ParentTaskIDs = []string{project}
		}
		if heading != "" {
			t.ActionGroupIDs = []string{heading}
		}
		if recurrence != "" {
			if err := json.Unmarshal([]byte(recurrence), &t.RecurrenceIDs); err != nil {
				return nil, err
			}
		}
		tasks = append(tasks, clearSentinels(t))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(tasks) != len(ids) {
		return nil, errors.New("selected task missing from mirror")
	}
	tags, err := db.QueryContext(ctx, `SELECT j.key,tt.tag_uuid FROM json_each(?) j
		CROSS JOIN task_tags tt ON tt.task_uuid=j.value ORDER BY j.key,tt.tag_uuid`, string(keys))
	if err != nil {
		return nil, err
	}
	defer tags.Close()
	for tags.Next() {
		var index int
		var tag string
		if err := tags.Scan(&index, &tag); err != nil {
			return nil, err
		}
		tasks[index].TagIDs = append(tasks[index].TagIDs, tag)
	}
	if err := tags.Err(); err != nil {
		return nil, err
	}
	out := summarizeTasks(tasks, headings, tool, today)
	for i := range out {
		out[i].HasNote = hasNote[i]
	}
	return out, nil
}

func pageTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0).UTC()
	return &t
}

func openPageDB(path string) (*sql.DB, error) {
	return sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}).String())
}

// Catalogs have no inherited task visibility rules. Return only the columns
// exposed by their respective MCP schemas.
func catalogWindow(ctx context.Context, db *sql.DB, q readQuery, p pageOptions) ([]any, int, error) {
	var args []any
	var fields, from string
	order := "uuid"
	switch q.Tool {
	case "things_list_areas":
		fields = "uuid,title"
		from = " FROM areas WHERE deleted=0"
	case "things_list_tags":
		fields = "uuid,title,shortcut"
		from = " FROM tags WHERE deleted=0"
	case "things_list_checklist_items":
		fields = "uuid,title,status"
		from = " FROM checklist_items WHERE deleted=0 AND task_uuid=?"
		args = append(args, q.Filters["task_uuid"])
		order = `"index",uuid`
	default:
		return nil, 0, fmt.Errorf("unknown catalog")
	}
	var total int
	if err := db.QueryRowContext(ctx, "SELECT count(*)"+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := db.QueryContext(ctx, "SELECT "+fields+from+" ORDER BY "+order+" LIMIT ? OFFSET ?", append(args, p.Limit, p.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]any, 0, p.Limit)
	for rows.Next() {
		switch q.Tool {
		case "things_list_areas":
			var x areaOutput
			err = rows.Scan(&x.UUID, &x.Title)
			items = append(items, x)
		case "things_list_tags":
			var x tagOutput
			err = rows.Scan(&x.UUID, &x.Title, &x.Shorthand)
			items = append(items, x)
		case "things_list_checklist_items":
			x := checklistOutput{Status: "open"}
			var status int
			err = rows.Scan(&x.UUID, &x.Title, &status)
			if status == int(things.TaskStatusCompleted) {
				x.Status = "completed"
			}
			items = append(items, x)
		}
		if err != nil {
			return nil, 0, err
		}
	}
	return items, total, rows.Err()
}

// Project pages include every visible heading, even when the task page is
// empty. Once the raw metadata exceeds the envelope budget the encoder will
// reject the whole page, so there is no need to read more rows or full titles.
func projectMetadata(ctx context.Context, db pageDB, project string) ([]*things.Task, error) {
	// SQLite text substr stops at NUL. Slice bytes like task titles and
	// preserve empty titles, for which a zero-length blob may scan as NULL.
	rows, err := db.QueryContext(ctx, hiddenTasks+`SELECT uuid,coalesce(substr(CAST(title AS BLOB),1,?), '') FROM tasks
 WHERE deleted=0 AND type=2 AND project_uuid=? AND uuid NOT IN (SELECT uuid FROM hidden)
 ORDER BY "index",uuid`, maxReadBytes+1, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*things.Task
	size := 0
	for rows.Next() {
		h := &things.Task{Type: things.TaskTypeHeading, ParentTaskIDs: []string{project}}
		if err := rows.Scan(&h.UUID, &h.Title); err != nil {
			return nil, err
		}
		out = append(out, h)
		size += len(h.UUID) + len(h.Title)
		if size > maxReadBytes {
			break
		}
	}
	return out, rows.Err()
}
