package main

import (
	"fmt"
	"sort"
	"time"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/arthursoares/things-cloud-sdk/sync"

	"github.com/pachamaker/things-cloud-mcp/domain/civil"
)

// listOpts adds pagination to the SDK query options; the SDK's QueryOpts has
// no Limit/Offset.
type listOpts struct {
	sync.QueryOpts
	Limit  int
	Offset int
}

// mirrorReader is the part of the SDK state the read model queries.
// *sync.State implements it; tests use a fake.
type mirrorReader interface {
	Task(uuid string) (*things.Task, error)
	AllTasks(opts sync.QueryOpts) ([]*things.Task, error)
	AllProjects(opts sync.QueryOpts) ([]*things.Task, error)
	AllAreas() ([]*things.Area, error)
	AllTags() ([]*things.Tag, error)
	TasksInProject(projectUUID string, opts sync.QueryOpts) ([]*things.Task, error)
	TasksInArea(areaUUID string, opts sync.QueryOpts) ([]*things.Task, error)
	HeadingsInProject(projectUUID string, opts sync.QueryOpts) ([]*things.Task, error)
	TasksUnderHeading(headingUUID string, opts sync.QueryOpts) ([]*things.Task, error)
}

// readModel wraps the SDK state with the list queries the server exposes.
type readModel struct {
	mirror mirrorReader
}

func readState() readModel {
	return readModel{mirror: mirrorState()}
}

// neverYear starts the years of Things' "never" sentinel: it stores 4001-01-01
// (64092211200) where a day value means "no date" (docs/protocol/things-cloud.md §4, KI-04).
const neverYear = 4000

// calendarDay returns nil for a day value that holds the "never" sentinel.
func calendarDay(d *time.Time) *time.Time {
	if d == nil || d.Year() >= neverYear {
		return nil
	}
	return d
}

// clearSentinels turns sentinel start dates and deadlines into "no date", so
// no list, view rule or output sees 4001-01-01 (KI-04). The completion date is
// an instant, not a day value, and is kept. The SDK builds a fresh Task per
// read, so changing it in place is safe.
func clearSentinels(t *things.Task) *things.Task {
	t.ScheduledDate = calendarDay(t.ScheduledDate)
	t.DeadlineDate = calendarDay(t.DeadlineDate)
	return t
}

func withoutSentinels(tasks []*things.Task, err error) ([]*things.Task, error) {
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		clearSentinels(t)
	}
	return tasks, nil
}

func (r readModel) Task(uuid string) (*things.Task, error) {
	t, err := r.mirror.Task(uuid)
	if err != nil || t == nil {
		return t, err
	}
	return clearSentinels(t), nil
}

func paginate[T any](items []T, opts listOpts) []T {
	if opts.Offset >= len(items) {
		return nil
	}
	items = items[opts.Offset:]
	if opts.Limit > 0 && opts.Limit < len(items) {
		items = items[:opts.Limit]
	}
	return items
}

// openList drops repeating templates and, unless closed items were asked for,
// canceled ones (KI-05). Things keeps a repeat rule on a hidden template and
// lists the instances it generates as to-dos; it shows the template itself only
// as its next occurrence in Upcoming, which no list here has yet (KI-36). The
// SDK's IncludeCompleted gate only excludes completed (status 3); Things hides
// canceled ones from open lists too.
func (r readModel) openList(tasks []*things.Task, err error, opts listOpts) ([]*things.Task, error) {
	if err != nil {
		return nil, err
	}
	if !opts.IncludeTrashed {
		tasks, err = r.withoutInheritedTrash(tasks)
		if err != nil {
			return nil, err
		}
	}
	open := tasks[:0:0]
	for _, t := range tasks {
		if t.IsRepeatingTemplate() || (!opts.IncludeCompleted && isClosed(t)) {
			continue
		}
		open = append(open, t)
	}
	return paginate(open, opts), nil
}

// Things can trash a project without setting tr on its descendants (DOC-134).
// Follow both parent links, including a heading that carries the project link.
func (r readModel) withoutInheritedTrash(tasks []*things.Task) ([]*things.Task, error) {
	cache := make(map[string]*things.Task, len(tasks))
	for _, t := range tasks {
		cache[t.UUID] = t
	}
	out := tasks[:0:0]
	for _, t := range tasks {
		if t.InTrash {
			continue
		}
		trashed, err := r.inheritsTrash(t, cache)
		if err != nil {
			return nil, err
		}
		if !trashed {
			out = append(out, t)
		}
	}
	return out, nil
}

func (r readModel) inheritsTrash(t *things.Task, cache map[string]*things.Task) (bool, error) {
	parents := append(append([]string(nil), t.ParentTaskIDs...), t.ActionGroupIDs...)
	seen := make(map[string]bool)
	for len(parents) != 0 {
		id := parents[len(parents)-1]
		parents = parents[:len(parents)-1]
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		parent, ok := cache[id]
		if !ok {
			var err error
			parent, err = r.mirror.Task(id)
			if err != nil {
				return false, fmt.Errorf("look up parent %s for trash status: %w", id, err)
			}
			cache[id] = parent
		}
		if parent == nil {
			continue
		}
		if parent.InTrash {
			return true, nil
		}
		parents = append(parents, parent.ParentTaskIDs...)
		parents = append(parents, parent.ActionGroupIDs...)
	}
	return false, nil
}

func paged[T any](items []T, err error, opts listOpts) ([]T, error) {
	if err != nil {
		return nil, err
	}
	return paginate(items, opts), nil
}

func (r readModel) AllTasks(opts listOpts) ([]*things.Task, error) {
	tasks, err := withoutSentinels(r.mirror.AllTasks(opts.QueryOpts))
	if err == nil {
		orderReadTasks(tasks)
	}
	return r.openList(tasks, err, opts)
}

func (r readModel) AllProjects(opts listOpts) ([]*things.Task, error) {
	tasks, err := withoutSentinels(r.mirror.AllProjects(opts.QueryOpts))
	if err == nil {
		orderReadTasks(tasks)
	}
	return r.openList(tasks, err, opts)
}

func (r readModel) AllAreasWithOpts(opts listOpts) ([]*things.Area, error) {
	areas, err := r.mirror.AllAreas()
	return paged(areas, err, opts)
}

func (r readModel) AllTagsWithOpts(opts listOpts) ([]*things.Tag, error) {
	tags, err := r.mirror.AllTags()
	return paged(tags, err, opts)
}

// tasksInView classifies every to-do locally instead of using the SDK's
// TasksIn* queries, which drop overdue and arrived-but-unconfirmed items from
// every list (spike report §4 B3). "Today" is the owner's day (ADR-0003).
func (r readModel) tasksInView(view listView, opts listOpts) ([]*things.Task, error) {
	return r.tasksInViewOn(view, opts, ownerToday())
}

// tasksInViewOn classifies as of the given day; the conformance harness
// replays snapshots on the day they were taken (ADR-0005).
func (r readModel) tasksInViewOn(view listView, opts listOpts, today civil.Date) ([]*things.Task, error) {
	tasks, err := withoutSentinels(r.mirror.AllTasks(opts.QueryOpts))
	if err != nil {
		return nil, err
	}
	orderReadTasks(tasks)
	tasks = tasksInView(tasks, view, today)
	return r.openList(tasks, nil, opts)
}

func (r readModel) TasksInInbox(opts listOpts) ([]*things.Task, error) {
	return r.tasksInView(viewInbox, opts)
}

func (r readModel) TasksInToday(opts listOpts) ([]*things.Task, error) {
	return r.tasksInView(viewToday, opts)
}

func (r readModel) TasksInAnytime(opts listOpts) ([]*things.Task, error) {
	return r.tasksInView(viewAnytime, opts)
}

func (r readModel) TasksInSomeday(opts listOpts) ([]*things.Task, error) {
	return r.tasksInView(viewSomeday, opts)
}

func (r readModel) TasksInUpcoming(opts listOpts) ([]*things.Task, error) {
	return r.tasksInView(viewUpcoming, opts)
}

// TasksInProject lists a project's to-dos as Things groups them: those directly
// in the project, then each heading's to-dos in heading order, each group by
// index. A to-do under a heading carries it in agr and usually no pr, so the
// SDK's TasksInProject misses it (KI-13). headings are all the project's
// headings, for their titles.
func (r readModel) TasksInProject(projectUUID string, opts listOpts) (tasks, headings []*things.Task, err error) {
	headings, err = r.mirror.HeadingsInProject(projectUUID, sync.QueryOpts{IncludeCompleted: true, IncludeTrashed: true})
	if err != nil {
		return nil, nil, err
	}
	orderReadTasks(headings)
	ofProject := make(map[string]bool, len(headings))
	for _, h := range headings {
		ofProject[h.UUID] = true
	}
	direct, err := r.mirror.TasksInProject(projectUUID, opts.QueryOpts)
	if err != nil {
		return nil, nil, err
	}
	orderReadTasks(direct)
	for _, t := range direct {
		if len(t.ActionGroupIDs) == 0 || !ofProject[t.ActionGroupIDs[0]] {
			tasks = append(tasks, t)
		}
	}
	for _, h := range headings {
		// A trashed heading's to-dos count as trashed with it; whether Things
		// also sets their tr is not verified.
		if h.InTrash && !opts.IncludeTrashed {
			continue
		}
		under, err := r.mirror.TasksUnderHeading(h.UUID, opts.QueryOpts)
		if err != nil {
			return nil, nil, err
		}
		orderReadTasks(under)
		tasks = append(tasks, under...)
	}
	for _, t := range tasks {
		clearSentinels(t)
	}
	tasks, err = r.openList(tasks, nil, opts)
	return tasks, headings, err
}

func (r readModel) TasksInArea(areaUUID string, opts listOpts) ([]*things.Task, error) {
	tasks, err := withoutSentinels(r.mirror.TasksInArea(areaUUID, opts.QueryOpts))
	if err == nil {
		orderReadTasks(tasks)
	}
	return r.openList(tasks, err, opts)
}

// CompletedTasksInRange returns completed to-dos, most recent first.
// completedAfter is inclusive, completedBefore is exclusive.
func (r readModel) CompletedTasksInRange(limit int, completedAfter, completedBefore *time.Time) ([]*things.Task, error) {
	tasks, err := withoutSentinels(r.mirror.AllTasks(sync.QueryOpts{IncludeCompleted: true}))
	if err != nil {
		return nil, err
	}
	tasks, err = r.withoutInheritedTrash(tasks)
	if err != nil {
		return nil, err
	}
	return completedInRange(tasks, limit, completedAfter, completedBefore), nil
}

func completedInRange(tasks []*things.Task, limit int, completedAfter, completedBefore *time.Time) []*things.Task {
	if limit <= 0 {
		limit = 50
	}
	var out []*things.Task
	for _, t := range tasks {
		if t.IsRepeatingTemplate() || t.Status != things.TaskStatusCompleted || t.CompletionDate == nil {
			continue
		}
		if completedAfter != nil && t.CompletionDate.Before(*completedAfter) {
			continue
		}
		if completedBefore != nil && !t.CompletionDate.Before(*completedBefore) {
			continue
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CompletionDate.Equal(*out[j].CompletionDate) {
			return out[i].UUID < out[j].UUID
		}
		return out[i].CompletionDate.After(*out[j].CompletionDate)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func orderReadTasks(tasks []*things.Task) {
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Index == tasks[j].Index {
			return tasks[i].UUID < tasks[j].UUID
		}
		return tasks[i].Index < tasks[j].Index
	})
}
