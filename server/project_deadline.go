package main

import (
	"context"
	"fmt"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/pachamaker/things-cloud-mcp/domain/civil"
)

func mcpUpdateProject(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	id, err := triageUUID(req, "project_uuid")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	raw, err := requiredReadString(req, "deadline")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if len(req.GetArguments()) != 2 {
		return mcp.NewToolResultError("only project_uuid and deadline are supported"), nil
	}
	status, err := updateProjectDeadline(ctx, id, raw)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return jsonToolResult(map[string]string{"status": status, "project_uuid": id, "deadline": raw}), nil
}

func updateProjectDeadline(ctx context.Context, id, raw string) (string, error) {
	u := newTaskUpdate()
	if raw == "none" {
		u.clearDeadline()
	} else {
		dd, err := parseDeadline(raw, ownerToday())
		if err != nil {
			return "", err
		}
		if civil.FromWire(dd).Year >= neverYear {
			return "", invalidInputf("deadline must be before year %d", neverYear)
		}
		u.deadline(dd)
	}
	if _, err := mirror.SyncNowForWrite(); err != nil {
		return "", err
	}
	var checked readRevisionState
	var matches bool
	inspect := func(r readModel, s readRevisionState) error {
		item, err := activeTriageObject(r.mirror, id, things.TaskTypeProject)
		if err != nil {
			return err
		}
		if item.Status != things.TaskStatusPending {
			return invalidInputf("project must be open")
		}
		current := "none"
		if d := calendarDay(item.DeadlineDate); d != nil {
			current = civil.FromWireTime(*d).String()
		}
		matches = current == raw
		checked = s
		return nil
	}
	if err := mirror.withReadContext(ctx, inspect); err != nil {
		return "", err
	}
	if matches {
		return "unchanged", nil
	}
	if err := historyWrite(checked.Identity, writeEnvelope{id: id, action: 1, kind: "Task6", payload: u.build()}); err != nil {
		return "", err
	}
	if _, err := mirror.SyncNow(); err != nil {
		return "", fmt.Errorf("project deadline accepted, read-back failed: %w", err)
	}
	original := checked
	if err := mirror.withReadContext(ctx, inspect); err != nil {
		return "", fmt.Errorf("project deadline accepted, read-back failed: %w", err)
	}
	if original.Identity.key != checked.Identity.key || original.Generation != checked.Generation || !matches {
		return "", fmt.Errorf("project deadline accepted but could not be verified, reread before retrying")
	}
	return "updated", nil
}
