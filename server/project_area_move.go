package main

import (
	"context"
	"fmt"
	"math"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/arthursoares/things-cloud-sdk/sync"
	"github.com/mark3labs/mcp-go/mcp"
)

type projectAreaMoveResult struct {
	Status  string `json:"status"`
	Project string `json:"project_uuid"`
	Area    string `json:"area_uuid"`
	Index   int    `json:"index"`
}

func mcpMoveProject(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	project, err := triageUUID(req, "project_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	area, err := triageUUID(req, "area_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	result, err := moveProjectToArea(project, area)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonToolResult(result), nil
}

func moveProjectToArea(project, area string) (projectAreaMoveResult, error) {
	var result projectAreaMoveResult
	if _, err := mirror.SyncNowForWrite(); err != nil {
		return result, err
	}
	var checked readRevisionState
	err := mirror.withRead(func(r readModel, s readRevisionState) error {
		item, err := activeTriageObject(r.mirror, project, things.TaskTypeProject)
		if err != nil {
			return err
		}
		areas, err := r.mirror.AllAreas()
		if err != nil {
			return err
		}
		found := false
		for _, candidate := range areas {
			if candidate.UUID == area {
				found = true
				break
			}
		}
		if !found {
			return invalidInputf("area_uuid must identify an existing Area")
		}
		result = projectAreaMoveResult{Status: "unchanged", Project: project, Area: area, Index: item.Index}
		if projectInArea(item, area) {
			return nil
		}
		index, err := projectAreaStartIndex(r.mirror, area)
		if err != nil {
			return err
		}
		checked = s
		result.Status, result.Index = "moved", index
		return writeProjectAreaMove(s.Identity, result)
	})
	if err != nil || result.Status == "unchanged" {
		return result, err
	}
	if _, err := mirror.SyncNow(); err != nil {
		return result, fmt.Errorf("project move accepted; read-back failed: %w", err)
	}
	err = mirror.withRead(func(r readModel, s readRevisionState) error {
		if s.Identity.key != checked.Identity.key || s.Generation != checked.Generation {
			return fmt.Errorf("account history changed")
		}
		item, err := activeTriageObject(r.mirror, project, things.TaskTypeProject)
		if err != nil {
			return err
		}
		if !projectInArea(item, area) || item.Index != result.Index {
			return fmt.Errorf("project placement differs from the submitted move")
		}
		return nil
	})
	if err != nil {
		return result, fmt.Errorf("project move accepted; read-back failed: %w", err)
	}
	return result, nil
}

func projectInArea(project *things.Task, area string) bool {
	return len(project.AreaIDs) == 1 && project.AreaIDs[0] == area
}

func projectAreaStartIndex(m mirrorReader, area string) (int, error) {
	opts := sync.QueryOpts{}
	projects, err := m.AllProjects(opts)
	if err != nil {
		return 0, err
	}
	tasks, err := m.TasksInArea(area, opts)
	if err != nil {
		return 0, err
	}
	lowest, found := 0, false
	for _, group := range [][]*things.Task{projects, tasks} {
		for _, item := range group {
			if projectInArea(item, area) && !isClosed(item) && (!found || item.Index < lowest) {
				lowest, found = item.Index, true
			}
		}
	}
	if lowest == math.MinInt {
		return 0, invalidInputf("target Area has no available index before its first item")
	}
	if found {
		return lowest - 1, nil
	}
	return 0, nil
}

func writeProjectAreaMove(identity mirrorIdentity, result projectAreaMoveResult) error {
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return fmt.Errorf("%w: account history changed; reread the project before retrying", errTriageConflict)
	}
	writer := *history
	err := writer.WriteAtAncestor(identity.cursor, writeEnvelope{
		id: result.Project, action: 1, kind: "Task7",
		payload: map[string]any{"ar": []string{result.Area}, "ix": result.Index, "md": nowTs()},
	})
	if isConflictError(err) {
		return fmt.Errorf("%w: reread the project and target Area before retrying", errTriageConflict)
	}
	if err != nil {
		return fmt.Errorf("project move outcome unknown; reread the project before retrying: %w", redactRequestURL(err))
	}
	return nil
}
