//go:build e2e

package main

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	things "github.com/arthursoares/things-cloud-sdk"
)

type recurrentProjectCandidate struct {
	area                 string
	templates, instances int
}

func sandboxTestProjectTitle(title string) bool {
	title = strings.ToLower(strings.TrimSpace(title))
	for _, prefix := range []string{"qa-", "qa ", "qa_", "seed ", "test ", "test-", "тест ", "тест-", "[e2e-"} {
		if strings.HasPrefix(title, prefix) {
			return true
		}
	}
	return false
}

// Follow the raw parent or heading chain, including nested to-dos and templates
// that normal MCP project lists hide. Ignore conflicting or cyclic links.
func recurrenceProjectRoot(live map[string]*foldedEntity, id string) string {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		item := live[id]
		if item == nil || !hasKindPrefix(item, "Task") {
			return ""
		}
		var trashed bool
		if json.Unmarshal(item.Fields["tr"], &trashed) == nil && trashed {
			return ""
		}
		switch kind, _ := jsonInt(item.Fields["tp"]); kind {
		case 1:
			return id
		}
		parents, headings := jsonIDs(item.Fields["pr"]), jsonIDs(item.Fields["agr"])
		if len(parents) > 1 || len(headings) > 1 {
			return ""
		}
		switch {
		case len(parents) == 1:
			id = parents[0]
		case len(headings) == 1:
			id = headings[0]
		default:
			return ""
		}
	}
	return ""
}

func hasActiveRepeatRule(task *foldedEntity) bool {
	if task == nil || !hasKindPrefix(task, "Task") {
		return false
	}
	var rule map[string]json.RawMessage
	return json.Unmarshal(task.Fields["rr"], &rule) == nil && len(rule) > 0
}

func sandboxRecurringProjects(live map[string]*foldedEntity) map[string]recurrentProjectCandidate {
	projects := map[string]recurrentProjectCandidate{}
	for _, task := range live {
		if !hasKindPrefix(task, "Task") {
			continue
		}
		if typ, _ := jsonInt(task.Fields["tp"]); typ != 0 {
			continue
		}
		template := hasActiveRepeatRule(task)
		instance := slices.ContainsFunc(jsonIDs(task.Fields["rt"]), func(id string) bool {
			return hasActiveRepeatRule(live[id])
		})
		if !template && !instance {
			continue
		}
		projectID := recurrenceProjectRoot(live, task.UUID)
		if projectID == "" {
			continue
		}
		project := live[projectID]
		status, known := jsonInt(project.Fields["ss"])
		if !known || status != 0 || hasActiveRepeatRule(project) || len(jsonIDs(project.Fields["rt"])) != 0 {
			continue
		}
		areas := jsonIDs(project.Fields["ar"])
		if len(areas) > 1 || (len(areas) == 1 && (live[areas[0]] == nil || !hasKindPrefix(live[areas[0]], "Area"))) {
			continue
		}
		info := projects[projectID]
		if len(areas) == 1 {
			info.area = areas[0]
		}
		if template {
			info.templates++
		}
		if instance {
			info.instances++
		}
		projects[projectID] = info
	}
	return projects
}

// Cross-check raw history membership against the SDK mirror, including
// projects that are closed or trashed and cannot be moved by the MCP tool.
func mirrorRepeatProject(m mirrorReader, id string) (string, error) {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		task, err := m.Task(id)
		if err != nil || task == nil {
			return "", err
		}
		if task.Type == things.TaskTypeProject {
			return id, nil
		}
		switch {
		case len(task.ParentTaskIDs) == 1:
			id = task.ParentTaskIDs[0]
		case len(task.ActionGroupIDs) == 1:
			id = task.ActionGroupIDs[0]
		default:
			return "", nil
		}
	}
	return "", nil
}

func TestDiscoverRecurringProjectSandbox(t *testing.T) {
	h := startSandboxHarness(t, harnessReadOnly)
	items, _, err := h.observer.itemsSince(0)
	if err != nil {
		t.Fatal(err)
	}
	live := foldHistory(items)
	projects := sandboxRecurringProjects(live)
	type candidateReport struct {
		Project   string `json:"project_uuid"`
		Area      string `json:"source_area_uuid"`
		Templates int    `json:"templates"`
		Instances int    `json:"instances"`
	}
	tests := []candidateReport{}
	for project, info := range projects {
		if sandboxTestProjectTitle(live[project].title()) {
			tests = append(tests, candidateReport{project, info.area, info.templates, info.instances})
		}
	}
	slices.SortFunc(tests, func(a, b candidateReport) int { return strings.Compare(a.Project, b.Project) })
	var templates, instances int
	mirrorProjects := map[string]bool{}
	if err := mirror.withRead(func(r readModel, _ readRevisionState) error {
		for _, item := range live {
			if !hasKindPrefix(item, "Task") {
				continue
			}
			if kind, _ := jsonInt(item.Fields["tp"]); kind != 0 {
				continue
			}
			isTemplate := hasActiveRepeatRule(item)
			isInstance := slices.ContainsFunc(jsonIDs(item.Fields["rt"]), func(id string) bool {
				return hasActiveRepeatRule(live[id])
			})
			if !isTemplate && !isInstance {
				continue
			}
			if isTemplate {
				templates++
			}
			if isInstance {
				instances++
			}
			project, err := mirrorRepeatProject(r.mirror, item.UUID)
			if err != nil {
				return err
			}
			if project != "" {
				mirrorProjects[project] = true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if templates == 0 {
		t.Fatal("discovery did not recognize any live recurrence templates")
	}
	posts := h.cloud.stats().CommitPosts
	if posts != 0 {
		t.Fatalf("read-only discovery attempted %d POSTs", posts)
	}
	writeProjectAreaCapture(t, h, map[string]any{
		"active_projects_with_repeat": len(projects), "test_candidates": tests, "post_count": posts,
		"templates_inspected": templates, "instances_inspected": instances, "mirror_projects_with_repeat": len(mirrorProjects),
	})
	t.Logf("discovery summary: %d templates, %d instances, %d active projects with recurring children, %d projects linked in mirror, %d explicitly test-named; zero POSTs",
		templates, instances, len(projects), len(mirrorProjects), len(tests))
}

// Preserve each template and each linked instance found under the project.
// The linked template is kept even when only its instance is under the project.
func sandboxProjectRepeatSnapshot(live map[string]*foldedEntity, project string) map[string]*foldedEntity {
	repeats := map[string]*foldedEntity{}
	for _, task := range live {
		if !hasKindPrefix(task, "Task") {
			continue
		}
		if typ, _ := jsonInt(task.Fields["tp"]); typ != 0 {
			continue
		}
		templates := jsonIDs(task.Fields["rt"])
		if !hasActiveRepeatRule(task) && len(templates) == 0 {
			continue
		}
		if recurrenceProjectRoot(live, task.UUID) != project {
			continue
		}
		repeats[task.UUID] = task
		for _, id := range templates {
			if hasActiveRepeatRule(live[id]) {
				repeats[id] = live[id]
			}
		}
	}
	return repeats
}

func TestMoveRecurringProjectSandbox(t *testing.T) {
	projectTitle := os.Getenv("THINGS_E2E_RECURRING_PROJECT")
	sourceTitle, targetTitle := os.Getenv("THINGS_E2E_MOVE_SOURCE_AREA"), os.Getenv("THINGS_E2E_MOVE_TARGET_AREA")
	if !sandboxTestProjectTitle(projectTitle) || sourceTitle == "" || targetTitle == "" || sourceTitle == targetTitle {
		t.Fatal("an explicit sandbox test project title and two distinct Areas are required")
	}
	h := startSandboxHarness(t, harnessReadOnly)
	readHistory := func() map[string]*foldedEntity {
		t.Helper()
		items, _, err := h.observer.itemsSince(0)
		if err != nil {
			t.Fatal(err)
		}
		return foldHistory(items)
	}
	before := readHistory()
	areas := listAllPages[areaOutput](h, t, "things_list_areas", nil)
	findArea := func(title string) string {
		t.Helper()
		var id string
		for _, area := range areas {
			if area.Title == title {
				if id != "" {
					t.Fatal("a sandbox Area title is ambiguous")
				}
				id = area.UUID
			}
		}
		if validateUUID("area_uuid", id) != nil {
			t.Fatal("a configured sandbox Area does not exist")
		}
		return id
	}
	source, target := findArea(sourceTitle), findArea(targetTitle)
	var project string
	var info recurrentProjectCandidate
	for id, candidate := range sandboxRecurringProjects(before) {
		if before[id].title() != projectTitle || candidate.area != source {
			continue
		}
		if project != "" {
			t.Fatal("multiple matching test projects in the source Area")
		}
		project, info = id, candidate
	}
	if validateUUID("project_uuid", project) != nil {
		t.Fatal("the named active project with a live repeat was not found in the source Area; no write attempted")
	}
	originalRepeats := sandboxProjectRepeatSnapshot(before, project)
	weeklyPair := false
	for id, task := range originalRepeats {
		var rule map[string]json.RawMessage
		if json.Unmarshal(task.Fields["rr"], &rule) != nil {
			continue
		}
		frequency, _ := jsonInt(rule["fu"])
		if frequency != 256 || recurrenceProjectRoot(before, id) != project {
			continue
		}
		for childID, child := range originalRepeats {
			if slices.Contains(jsonIDs(child.Fields["rt"]), id) && recurrenceProjectRoot(before, childID) == project {
				weeklyPair = true
				break
			}
		}
	}
	if !weeklyPair {
		t.Fatal("no weekly template with a linked instance under the selected project; no write attempted")
	}
	originalProject := h.getTask(t, project)
	if originalProject.UUID != project || originalProject.Title != projectTitle || originalProject.Type != "project" || originalProject.Status != "open" ||
		originalProject.AreaID != info.area || originalProject.InTrash || originalProject.RecurrenceKind != "none" {
		t.Fatal("MCP read-back does not match the discovered open project")
	}
	originalMCPRepeats := make(map[string]taskOutput, len(originalRepeats))
	for id := range originalRepeats {
		task := h.getTask(t, id)
		task.Version = "" // The read version includes the account history cursor.
		originalMCPRepeats[id] = task
	}
	if h.cloud.stats().CommitPosts != 0 {
		t.Fatal("preflight attempted a commit")
	}

	// Only the approved one-project patch may leave the already guarded sandbox.
	h.firewall.mu.Lock()
	h.firewall.projectAreaMove = [2]string{project, target}
	h.firewall.mode = firewallProjectMoveOnly
	h.firewall.mu.Unlock()
	args := map[string]any{"project_uuid": project, "area_uuid": target}
	moved := decodeAs[projectAreaMoveResult](t, "project move", h.mustCall(t, "things_move_project", args))
	h.firewall.setMode(firewallReadOnly)
	if moved.Status != "moved" || moved.Project != project || moved.Area != target {
		t.Fatal("move returned unexpected project placement")
	}
	commits := h.cloud.committed()
	if h.cloud.stats().CommitPosts != 1 || len(commits) != 1 || len(commits[0].Items) != 1 || commits[0].Items[0].UUID != project {
		t.Fatal("expected precisely one POST modifying the original project only")
	}
	slot := commits[0].HeadIndex - 1
	events, _, err := h.observer.itemsSince(slot)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range events {
		if item.ServerIndex != slot {
			continue
		}
		count++
		if item.UUID != project || item.Kind != "Task7" || item.Action != 1 ||
			!slices.Equal(sortedKeys(item.Payload), []string{"ar", "ix", "md"}) {
			t.Fatal("Cloud history stored an unexpected move patch")
		}
	}
	if count != 1 {
		t.Fatal("Cloud history did not record a one-object move")
	}
	if _, err := mirror.SyncNow(); err != nil {
		t.Fatalf("sync after project move: %s", h.red.redact(err.Error()))
	}
	updatedProject := h.getTask(t, project)
	if updatedProject.AreaID != target || updatedProject.Index != moved.Index {
		t.Fatal("project did not retain its new Area and position after sync")
	}
	originalProject.AreaID, originalProject.Index, originalProject.Version = updatedProject.AreaID, updatedProject.Index, updatedProject.Version
	if !reflect.DeepEqual(originalProject, updatedProject) {
		t.Fatal("project fields changed outside of placement")
	}
	for id, before := range originalMCPRepeats {
		after := h.getTask(t, id)
		after.Version = ""
		if !reflect.DeepEqual(before, after) {
			t.Fatal("MCP returned a changed repeating task, template or instance")
		}
	}
	if !reflect.DeepEqual(originalRepeats, sandboxProjectRepeatSnapshot(readHistory(), project)) {
		t.Fatal("raw recurrence fields or project links changed after sync")
	}
	writeProjectAreaCapture(t, h, map[string]any{
		"project_uuid": project, "source_area_uuid": info.area, "target_area_uuid": target,
		"history_slot": slot, "recurrence_objects_unchanged": len(originalRepeats), "weekly_template_and_instance_verified": true,
		"templates_in_project": info.templates, "instances_in_project": info.instances, "post_count": 1,
	})
	t.Logf("verified project=%s source_area=%s target_area=%s slot=%d templates_in_project=%d instances_in_project=%d recurrence_objects_unchanged=%d POSTs=1", project, info.area, target, slot, info.templates, info.instances, len(originalRepeats))
}
