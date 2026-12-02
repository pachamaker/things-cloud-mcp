//go:build e2e

package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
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

func TestDiscoverRecurringProjectSandbox(t *testing.T) {
	h := startSandboxHarness(t, harnessReadOnly)
	items, _, err := h.observer.itemsSince(0)
	if err != nil {
		t.Fatal(err)
	}
	live := foldHistory(items)
	projects := sandboxRecurringProjects(live)
	var tests int
	for project, info := range projects {
		if sandboxTestProjectTitle(live[project].title()) {
			tests++
			t.Logf("test candidate project=%s source_area=%s templates=%d instances=%d", project, info.area, info.templates, info.instances)
		}
	}
	if posts := h.cloud.stats().CommitPosts; posts != 0 {
		t.Fatalf("read-only discovery attempted %d POSTs", posts)
	}
	t.Logf("discovery summary: %d active projects with recurring children; %d explicitly test-named; zero POSTs", len(projects), tests)
}
