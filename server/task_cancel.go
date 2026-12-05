package main

import (
	"context"
	"fmt"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/mark3labs/mcp-go/mcp"
)

func mcpCancelTask(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	uuid, err := req.RequireString("uuid")
	if err != nil {
		return mcp.NewToolResultError("uuid is required"), nil
	}
	if err := cancelTask(uuid); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return writeResult(map[string]string{"status": "canceled", "uuid": uuid}), nil
}

func cancelTask(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	if _, err := mirror.SyncNowForWrite(); err != nil {
		return err
	}
	var checked readRevisionState
	var written bool
	err := mirror.withRead(func(r readModel, s readRevisionState) error {
		task, err := requireActiveToDo(r.mirror, uuid)
		if err != nil {
			return err
		}
		trashed, err := r.inheritsTrash(task, make(map[string]*things.Task))
		if err != nil {
			return err
		}
		if trashed {
			return invalidInputf("to-do %s belongs to a container in the trash; restore its container first", uuid)
		}
		switch task.Status {
		case things.TaskStatusCanceled:
			return nil
		case things.TaskStatusPending:
			checked, written = s, true
			return writeTaskCancellation(checked.Identity, uuid)
		default:
			return invalidInputf("to-do %s must be open to cancel (KI-10)", uuid)
		}
	})
	if err != nil || !written {
		return err
	}
	if _, err := mirror.SyncNow(); err != nil {
		return fmt.Errorf("cancellation accepted; read-back failed: %w", err)
	}
	err = mirror.withRead(func(r readModel, s readRevisionState) error {
		if s.Identity.key != checked.Identity.key || s.Generation != checked.Generation {
			return fmt.Errorf("account history changed")
		}
		task, err := requireActiveToDo(r.mirror, uuid)
		if err != nil {
			return err
		}
		if task.Status != things.TaskStatusCanceled {
			return fmt.Errorf("task status differs from the submitted cancellation")
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("cancellation accepted; read-back failed: %w", err)
	}
	return nil
}

func writeTaskCancellation(identity mirrorIdentity, uuid string) error {
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return fmt.Errorf("cancellation conflict: account history changed; reread the task before retrying")
	}
	writer := *history
	err := writer.WriteAtAncestor(identity.cursor, taskCancellationEnvelope(uuid, nowTs()))
	if isConflictError(err) {
		return fmt.Errorf("cancellation conflict: reread the task before retrying")
	}
	if err != nil {
		return fmt.Errorf("cancellation outcome unknown; reread the task before retrying: %w", redactRequestURL(err))
	}
	return nil
}

func taskCancellationEnvelope(uuid string, timestamp float64) writeEnvelope {
	// This sparse update matches the observed Task7 cancellation at sandbox slot 1668.
	return writeEnvelope{id: uuid, action: 1, kind: "Task7", payload: map[string]any{
		"ss": things.TaskStatusCanceled, "sp": timestamp, "md": timestamp,
	}}
}
