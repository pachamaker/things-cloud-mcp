package main

import (
	"context"
	"fmt"
	"math"
	"slices"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/arthursoares/things-cloud-sdk/sync"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Only the isolated fake-cloud test harness enables the candidate encoders.
// Production support requires native captures and sandbox validation (KI-45).
var triageCandidateWrites bool

func triageHeadingQuery(id string) readQuery {
	return readQuery{Tool: "things_get_task", Filters: map[string]string{"uuid": id}}
}

func triageProjectQuery(id string) readQuery {
	return readQuery{Tool: "things_list_project_tasks", Filters: map[string]string{"project_uuid": id}, Order: "view-order-with-uuid-tiebreak"}
}

func triageEditOptions() []mcp.ToolOption {
	return []mcp.ToolOption{
		mcp.WithString("request_id", mcp.Required(), mcp.Description("Stable ID. Reuse it with the original arguments after a timeout.")),
		mcp.WithString("expected_version", mcp.Required(), mcp.Description("Use the version returned by heading detail or the revision returned by the project list, as the tool describes.")),
	}
}

func registerProjectTriageTools(addWrite func(mcp.Tool, server.ToolHandlerFunc)) {
	addWrite(mcp.NewTool("things_edit_heading", append(triageEditOptions(),
		mcp.WithDescription("Rename a heading. Use its detail version. Requires verified Things Cloud protocol support."),
		mcp.WithString("heading_uuid", mcp.Required()),
		mcp.WithString("title", mcp.Required()),
	)...), mcpEditHeading)
	addWrite(mcp.NewTool("things_delete_heading", append(triageEditOptions(),
		mcp.WithDescription("Move an empty heading to Trash. Use its detail version. Transfers require verified Things Cloud protocol support."),
		mcp.WithString("heading_uuid", mcp.Required()),
		mcp.WithString("move_to", mcp.Description("Project root UUID or another heading UUID in the same project.")),
	)...), mcpDeleteHeading)
	for _, name := range []string{"things_reorder_headings", "things_reorder_tasks"} {
		options := append(triageEditOptions(),
			mcp.WithDescription("Set an explicit sibling order. Use the project list revision. Requires verified Things Cloud protocol support."),
			mcp.WithString("project_uuid", mcp.Required()),
			mcp.WithArray("ordered_uuids", mcp.Required(), mcp.WithStringItems()),
		)
		headingOrder := name == "things_reorder_headings"
		if !headingOrder {
			options = append(options, mcp.WithString("heading_uuid", mcp.Description("Omit to reorder direct project tasks.")))
		}
		addWrite(mcp.NewTool(name, options...), func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcpTriageReorder(req, headingOrder), nil
		})
	}
}

func triageUUID(req mcp.CallToolRequest, key string) (string, error) {
	id, err := requiredReadString(req, key)
	if err != nil {
		return "", err
	}
	return id, validateUUID(key, id)
}

func activeTriageObject(m mirrorReader, id string, kind things.TaskType) (*things.Task, error) {
	item, err := m.Task(id)
	if err != nil {
		return nil, err
	}
	if item == nil || item.Type != kind {
		return nil, invalidInputf("%s must be %s", id, taskTypeName(kind))
	}
	if item.InTrash || isClosed(item) {
		return nil, invalidInputf("%s must be open and outside Trash", id)
	}
	if err := refuseRepeating(item, "object"); err != nil {
		return nil, err
	}
	return item, nil
}

func triageHeadingInProject(m mirrorReader, heading, project string) (*things.Task, error) {
	item, err := activeTriageObject(m, heading, things.TaskTypeHeading)
	if err != nil {
		return nil, err
	}
	if projectOfHeading(item) != project {
		return nil, invalidInputf("heading %s does not belong to project %s", heading, project)
	}
	return item, nil
}

func mcpEditHeading(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := triageUUID(req, "heading_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	title, err := requiredReadString(req, "title")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	record, err := guardedTriage(req, "edit_heading", triageHeadingQuery(id), func(m mirrorReader) (triagePlan, error) {
		heading, err := activeTriageObject(m, id, things.TaskTypeHeading)
		if err != nil {
			return triagePlan{}, err
		}
		if _, err := activeTriageObject(m, projectOfHeading(heading), things.TaskTypeProject); err != nil {
			return triagePlan{}, err
		}
		plan := triagePlan{UUID: id}
		if title == heading.Title {
			return plan, nil
		}
		if !triageCandidateWrites {
			return triagePlan{}, fmt.Errorf("not supported yet: heading rename requires reviewed native protocol evidence")
		}
		plan.Candidate = true
		plan.Items = []writeEnvelope{{id, 1, "Task6", newTaskUpdate().title(title).build()}}
		return plan, nil
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return readTriageHeading(record, "updated"), nil
}

func mcpDeleteHeading(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := triageUUID(req, "heading_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var destination string
	if _, ok := req.GetArguments()["move_to"]; ok {
		destination, err = triageUUID(req, "move_to")
		if err != nil || id == destination {
			return mcp.NewToolResultError("move_to must name a different heading or the owning project"), nil
		}
	}
	record, err := guardedTriage(req, "delete_heading", triageHeadingQuery(id), func(m mirrorReader) (triagePlan, error) {
		return prepareTriageDelete(m, id, destination)
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return readTriageHeading(record, "trashed"), nil
}

var allTriageItems = sync.QueryOpts{IncludeCompleted: true, IncludeTrashed: true}

func prepareTriageDelete(m mirrorReader, id, destination string) (triagePlan, error) {
	heading, err := activeTriageObject(m, id, things.TaskTypeHeading)
	if err != nil {
		return triagePlan{}, err
	}
	project := projectOfHeading(heading)
	if _, err := activeTriageObject(m, project, things.TaskTypeProject); err != nil {
		return triagePlan{}, err
	}
	plan := triagePlan{UUID: id}
	if destination == "" {
		if _, err := trashTarget(m, id); err != nil {
			return triagePlan{}, err
		}
	} else {
		var targetHeading string
		if destination != project {
			if _, err := triageHeadingInProject(m, destination, project); err != nil {
				return triagePlan{}, err
			}
			targetHeading = destination
		}
		members, err := m.TasksUnderHeading(id, allTriageItems)
		if err != nil {
			return triagePlan{}, err
		}
		for _, member := range members {
			if !triageMovable(member) {
				return triagePlan{}, invalidInputf("cannot transfer all heading members: a task is archived, repeating or in Trash")
			}
		}
		if len(members) > 0 {
			if !triageCandidateWrites {
				return triagePlan{}, fmt.Errorf("not supported yet: heading deletion with transfer requires reviewed native protocol evidence")
			}
			plan.Candidate = true
			existing, err := triageSiblings(m, project, targetHeading, false)
			if err != nil {
				return triagePlan{}, err
			}
			next := 0
			for _, task := range existing {
				if task.Index > next {
					next = task.Index
				}
			}
			if next > math.MaxInt-len(members) {
				return triagePlan{}, invalidInputf("destination order exceeds the supported range")
			}
			orderReadTasks(members)
			for i, member := range members {
				payload := newTaskUpdate().project(project).clearArea().build()
				payload["agr"] = []string{}
				if targetHeading != "" {
					payload["agr"] = []string{targetHeading}
				}
				payload["ix"] = next + i + 1
				plan.Items = append(plan.Items, writeEnvelope{member.UUID, 1, "Task6", payload})
			}
		}
	}
	plan.Items = append(plan.Items, writeEnvelope{id, 1, "Task6", newTaskUpdate().trash(true).build()})
	return plan, nil
}

func triageMovable(t *things.Task) bool {
	return !t.InTrash && !isClosed(t) && !t.IsRepeatingTemplate() && !t.IsRepeatingInstance()
}

func triageSiblings(m mirrorReader, project, heading string, headings bool) ([]*things.Task, error) {
	if headings {
		return m.HeadingsInProject(project, allTriageItems)
	}
	if heading != "" {
		return m.TasksUnderHeading(heading, allTriageItems)
	}
	items, err := m.TasksInProject(project, allTriageItems)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(t *things.Task) bool { return len(t.ActionGroupIDs) != 0 }), nil
}

func triageOrder(items []*things.Task) []string {
	orderReadTasks(items)
	order := make([]string, 0, len(items))
	for _, item := range items {
		if triageMovable(item) {
			order = append(order, item.UUID)
		}
	}
	return order
}

func mcpTriageReorder(req mcp.CallToolRequest, headings bool) *mcp.CallToolResult {
	project, err := triageUUID(req, "project_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	var heading string
	if headings {
		if _, ok := req.GetArguments()["heading_uuid"]; ok {
			return mcp.NewToolResultError("heading_uuid is only valid for ordering tasks")
		}
	} else if _, ok := req.GetArguments()["heading_uuid"]; ok {
		heading, err = triageUUID(req, "heading_uuid")
		if err != nil {
			return mcp.NewToolResultError(err.Error())
		}
	}
	order, err := req.RequireStringSlice("ordered_uuids")
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	operation := "reorder_tasks"
	if headings {
		operation = "reorder_headings"
	}
	query := triageProjectQuery(project)
	record, err := guardedTriage(req, operation, query, func(m mirrorReader) (triagePlan, error) {
		if _, err := activeTriageObject(m, project, things.TaskTypeProject); err != nil {
			return triagePlan{}, err
		}
		if heading != "" {
			if _, err := triageHeadingInProject(m, heading, project); err != nil {
				return triagePlan{}, err
			}
		}
		items, err := triageSiblings(m, project, heading, headings)
		if err != nil {
			return triagePlan{}, err
		}
		current := triageOrder(items)
		set := make(map[string]bool, len(current))
		for _, id := range current {
			set[id] = true
		}
		for _, id := range order {
			if !set[id] {
				return triagePlan{}, invalidInputf("ordered_uuids contains a duplicate or ineligible object")
			}
			delete(set, id)
		}
		if len(set) != 0 {
			return triagePlan{}, invalidInputf("ordered_uuids must contain every eligible sibling")
		}
		plan := triagePlan{UUID: project}
		if slices.Equal(current, order) {
			return plan, nil
		}
		if !triageCandidateWrites {
			return triagePlan{}, fmt.Errorf("not supported yet: project reorder requires reviewed native protocol evidence")
		}
		if len(items) != len(current) {
			return triagePlan{}, invalidInputf("cannot reorder this scope without rewriting archived, repeating or trashed entries")
		}
		plan.Candidate = true
		byID := make(map[string]*things.Task, len(items))
		for _, item := range items {
			byID[item.UUID] = item
		}
		for index, id := range order {
			if byID[id].Index != index {
				payload := newTaskUpdate().build()
				payload["ix"] = index
				plan.Items = append(plan.Items, writeEnvelope{id, 1, "Task6", payload})
			}
		}
		return plan, nil
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	var actual []string
	var revision string
	err = readTriageState(record, func(r readModel, s readRevisionState) error {
		items, err := triageSiblings(r.mirror, project, heading, headings)
		if err != nil {
			return err
		}
		actual = triageOrder(items)
		revision, err = makeReadRevision(s, query)
		return err
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("write confirmed; read-back failed: %v", err))
	}
	status := "reordered"
	if !slices.Equal(actual, order) {
		status = "order_changed_after_commit"
	}
	return boundedReadResult(struct {
		Status   string   `json:"status"`
		Order    []string `json:"ordered_uuids"`
		Revision string   `json:"revision"`
	}{status, actual, revision})
}

func mcpGuardedMoveTask(req mcp.CallToolRequest, id string) *mcp.CallToolResult {
	if err := validateUUID("uuid", id); err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	for key := range req.GetArguments() {
		switch key {
		case "uuid", "project", "heading", "expected_version", "request_id":
		default:
			return mcp.NewToolResultError("guarded things_edit_task supports project and heading moves; send other edits separately")
		}
	}
	var project, heading string
	for field, dst := range map[string]*string{"project": &project, "heading": &heading} {
		if _, ok := req.GetArguments()[field]; ok {
			value, err := triageUUID(req, field)
			if err != nil {
				return mcp.NewToolResultError(err.Error())
			}
			*dst = value
		}
	}
	if project == "" && heading == "" {
		return mcp.NewToolResultError("project or heading is required for a guarded move")
	}
	query := triageHeadingQuery(id)
	record, err := guardedTriage(req, "move_task", query, func(m mirrorReader) (triagePlan, error) {
		task, err := activeTriageObject(m, id, things.TaskTypeTask)
		if err != nil {
			return triagePlan{}, err
		}
		if inherited, err := (readModel{mirror: m}).inheritsTrash(task, make(map[string]*things.Task)); err != nil {
			return triagePlan{}, err
		} else if inherited {
			return triagePlan{}, invalidInputf("task inherits Trash from its container")
		}
		targetProject := project
		if heading != "" {
			target, err := activeTriageObject(m, heading, things.TaskTypeHeading)
			if err != nil {
				return triagePlan{}, err
			}
			targetProject = projectOfHeading(target)
			if project != "" && project != targetProject {
				return triagePlan{}, invalidInputf("heading is outside the specified project")
			}
			if !triageCandidateWrites {
				return triagePlan{}, fmt.Errorf("not supported yet: guarded heading assignment requires reviewed native protocol evidence")
			}
		}
		if _, err := activeTriageObject(m, targetProject, things.TaskTypeProject); err != nil {
			return triagePlan{}, err
		}
		u := newTaskUpdate().project(targetProject)
		if heading != "" {
			u.fields["agr"] = []string{heading}
			u.clearArea()
		} else {
			if len(task.ActionGroupIDs) != 0 {
				u.fields["agr"] = []string{}
			}
			if task.Schedule == things.TaskScheduleInbox {
				u.schedule(1, nil, nil)
			}
		}
		return triagePlan{UUID: id, Candidate: heading != "", Items: []writeEnvelope{{id, 1, "Task6", u.build()}}}, nil
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	var detail taskOutput
	err = readTriageState(record, func(r readModel, s readRevisionState) error {
		task, err := r.Task(id)
		if err != nil {
			return err
		}
		if task == nil {
			return fmt.Errorf("task missing")
		}
		detail, err = formatTaskDetail(r, task)
		if err != nil {
			return err
		}
		detail.Version, err = makeReadRevision(s, query)
		return err
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("write confirmed for %s; read-back failed: %v", id, err))
	}
	if detail.HeadingID != heading || (project != "" && detail.ProjectID != project) {
		return mcp.NewToolResultError(fmt.Sprintf("write confirmed for %s; placement changed after commit", id))
	}
	type placement struct {
		UUID      string `json:"uuid"`
		Version   string `json:"version"`
		ProjectID string `json:"project_id"`
		HeadingID string `json:"heading_id,omitempty"`
		Index     int    `json:"index"`
	}
	return boundedReadResult(struct {
		Status string    `json:"status"`
		UUID   string    `json:"uuid"`
		Task   placement `json:"task"`
	}{"updated", id, placement{id, detail.Version, detail.ProjectID, detail.HeadingID, detail.Index}})
}
