package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	things "github.com/arthursoares/things-cloud-sdk"
	"github.com/mark3labs/mcp-go/mcp"
)

type triageRecord struct {
	Intent    string
	History   string
	Ancestor  int
	Anchor    string
	Epoch     int64
	Confirmed bool
	UUID      string
	Candidate bool
	Items     map[string]json.RawMessage
}

type triageItem struct {
	id  string
	raw json.RawMessage
}

func (i triageItem) UUID() string                 { return i.id }
func (i triageItem) MarshalJSON() ([]byte, error) { return i.raw, nil }

var triageMu sync.Mutex

var errTriageConflict = errors.New("write conflict")

func triageHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func openTriageRequests(path string) (*sql.DB, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS requests (id TEXT PRIMARY KEY, record BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS epoch (id INTEGER PRIMARY KEY CHECK(id=1), value INTEGER NOT NULL);
INSERT OR IGNORE INTO epoch(id, value) VALUES (1, 0);`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func advanceTriageEpoch(mirrorPath string) error {
	path := mirrorPath + ".requests"
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := openTriageRequests(path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec("UPDATE epoch SET value = value + 1 WHERE id = 1")
	return err
}

func readTriageRecord(db *sql.DB, id string) (triageRecord, bool, error) {
	var raw []byte
	err := db.QueryRow("SELECT record FROM requests WHERE id = ?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return triageRecord{}, false, nil
	}
	if err != nil {
		return triageRecord{}, false, err
	}
	var record triageRecord
	err = json.Unmarshal(raw, &record)
	return record, err == nil, err
}

func saveTriageRecord(db *sql.DB, id string, record triageRecord) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO requests(id, record) VALUES (?, ?)", id, raw)
	return err
}

func triageArguments(req mcp.CallToolRequest) (id, version string, err error) {
	id, err = requiredReadString(req, "request_id")
	if err != nil || len(id) > 128 {
		return "", "", invalidInputf("request_id must be a non-empty string of at most 128 bytes")
	}
	version, err = requiredReadString(req, "expected_version")
	if err != nil || len(version) != sha256.Size*2 {
		return "", "", invalidInputf("expected_version must be the current revision from the documented MCP read")
	}
	return id, version, nil
}

type triagePlan struct {
	UUID      string
	Candidate bool
	Items     []writeEnvelope
}

func guardedTriage(req mcp.CallToolRequest, operation string, query readQuery,
	prepare func(mirrorReader) (triagePlan, error),
) (triageRecord, error) {
	requestID, version, err := triageArguments(req)
	if err != nil {
		return triageRecord{}, err
	}
	intent, err := json.Marshal(struct {
		Operation string
		Arguments map[string]any
	}{operation, req.GetArguments()})
	if err != nil {
		return triageRecord{}, invalidInputf("invalid arguments")
	}
	fingerprint := triageHash(intent)
	triageMu.Lock()
	defer triageMu.Unlock()

	db, err := openTriageRequests(mirrorDB.path + ".requests")
	if err != nil {
		return triageRecord{}, fmt.Errorf("open request ledger: %w", err)
	}
	defer db.Close()
	id := triageHash([]byte(requestID))
	record, replay, err := readTriageRecord(db, id)
	if err != nil {
		return triageRecord{}, fmt.Errorf("read request ledger: %w", err)
	}
	if replay && record.Intent != fingerprint {
		return triageRecord{}, invalidInputf("request_id was already used with different arguments")
	}
	if err := syncForWrite(); err != nil {
		return triageRecord{}, err
	}
	if _, err := mirror.SyncNow(); err != nil {
		return triageRecord{}, err
	}

	err = mirror.withRead(func(r readModel, s readRevisionState) error {
		historyID := triageHash([]byte(s.Identity.key))
		var epoch int64
		if err := db.QueryRow("SELECT value FROM epoch WHERE id = 1").Scan(&epoch); err != nil {
			return fmt.Errorf("read request ledger generation: %w", err)
		}
		if replay {
			if record.History != historyID || record.Epoch != epoch {
				return invalidInputf("account history changed or its mirror was rebuilt; request_id cannot be replayed")
			}
			if record.Confirmed {
				return nil
			}
		} else {
			current, err := makeReadRevision(s, query)
			if err != nil {
				return err
			}
			if version != current {
				return invalidInputf("stale version: reread the object or project before starting a new request")
			}
			plan, err := prepare(r.mirror)
			if err != nil {
				return err
			}
			record = triageRecord{
				Intent: fingerprint, History: historyID, Ancestor: s.Identity.cursor, UUID: plan.UUID, Epoch: epoch,
				Candidate: plan.Candidate,
				Items:     make(map[string]json.RawMessage, len(plan.Items)),
			}
			for _, env := range plan.Items {
				if _, exists := record.Items[env.id]; exists {
					return fmt.Errorf("duplicate object in triage commit")
				}
				raw, err := env.MarshalJSON()
				if err != nil {
					return err
				}
				record.Items[env.id] = raw
			}
			if err := validateTriageRecord(record); err != nil {
				return err
			}
			if len(record.Items) != 0 {
				record.Anchor, err = captureTriageAnchor(s.Identity)
				if err != nil {
					return err
				}
			}
			if err := saveTriageRecord(db, id, record); err != nil {
				return fmt.Errorf("persist request before submitting: %w", err)
			}
		}
		if err := submitTriageRecord(record, s.Identity, replay); err != nil {
			return err
		}
		record.Confirmed = true
		raw, err := json.Marshal(record)
		if err == nil {
			_, err = db.Exec("UPDATE requests SET record = ? WHERE id = ?", raw, id)
		}
		if err != nil {
			return fmt.Errorf("write confirmed for %s; unable to record confirmation: %w", record.UUID, err)
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errTriageConflict) {
			// A normal read can reuse the sync from just before the failed POST.
			_, _ = mirror.SyncNow()
		}
		return triageRecord{}, err
	}
	return record, nil
}

func validateTriageRecord(record triageRecord) error {
	if record.Candidate && !triageCandidateWrites {
		return fmt.Errorf("not supported yet: stored request requires reviewed native protocol evidence")
	}
	for id, raw := range record.Items {
		var envelope struct {
			Action int                        `json:"t"`
			Kind   string                     `json:"e"`
			Fields map[string]json.RawMessage `json:"p"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || envelope.Kind != "Task6" ||
			(envelope.Action != 1 && !(record.Candidate && envelope.Action == 0)) ||
			!isBase58UUID(id) || len(envelope.Fields) == 0 {
			return fmt.Errorf("request ledger contains an unsupported wire item")
		}
		for field := range envelope.Fields {
			if field == "rr" || (field == "rt" && envelope.Action != 0) {
				return fmt.Errorf("request ledger contains an unsupported recurrence field")
			}
			if !record.Candidate {
				switch field {
				case "md", "tr", "pr", "agr", "st", "sr", "tir":
				default:
					return fmt.Errorf("request ledger contains an unverified mutation field")
				}
			}
		}
	}
	return nil
}

func submitTriageRecord(record triageRecord, identity mirrorIdentity, replay bool) error {
	if err := validateTriageRecord(record); err != nil {
		return err
	}
	if len(record.Items) == 0 {
		return nil
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return invalidInputf("account history changed before submitting")
	}
	writer := *history
	if replay {
		if record.Anchor == "" || record.Ancestor <= 0 {
			return fmt.Errorf("write outcome unknown: request has no history anchor")
		}
		previous, found, err := loadTriageSlot(&writer, record.Ancestor-1)
		if err != nil {
			return fmt.Errorf("write outcome unknown: read history anchor: %w", err)
		}
		if !found || triageCommitFingerprint(previous) != record.Anchor {
			return fmt.Errorf("write outcome unknown: history changed at the original ancestor")
		}
		slot, found, err := loadTriageSlot(&writer, record.Ancestor)
		if err != nil {
			return fmt.Errorf("write outcome unknown: read original history slot: %w", err)
		}
		if found {
			if sameTriageCommit(record.Items, slot) {
				return nil
			}
			// A serializer change or partial response must not be interpreted
			// as proof that an overlapping request was never applied.
			for id := range record.Items {
				if _, exists := slot[id]; exists {
					return fmt.Errorf("write outcome unknown: original slot contains an expected object with different content")
				}
			}
			return fmt.Errorf("%w: a different commit occupied the original slot", errTriageConflict)
		}
		if writer.LatestServerIndex != record.Ancestor {
			return fmt.Errorf("write outcome unknown: original slot is unavailable")
		}
	}
	writer.LatestServerIndex = record.Ancestor
	items := make([]things.Identifiable, 0, len(record.Items))
	for id, raw := range record.Items {
		items = append(items, triageItem{id: id, raw: raw})
	}
	err := writer.Write(items...)
	if isConflictError(err) {
		return fmt.Errorf("%w: retry the same request_id to reconcile its outcome", errTriageConflict)
	}
	if err != nil {
		return fmt.Errorf("write outcome unknown: retry the same request_id: %w", redactRequestURL(err))
	}
	return nil
}

func captureTriageAnchor(identity mirrorIdentity) (string, error) {
	if identity.cursor <= 0 {
		return "", invalidInputf("there is no history anchor for this request")
	}
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return "", invalidInputf("account history changed before submitting")
	}
	reader := *history
	slot, found, err := loadTriageSlot(&reader, identity.cursor-1)
	if err != nil {
		return "", fmt.Errorf("read prior history slot: %w", err)
	}
	if !found {
		return "", fmt.Errorf("%w: previous history slot is unavailable", errTriageConflict)
	}
	anchor := triageCommitFingerprint(slot)
	if anchor == "" {
		return "", fmt.Errorf("fingerprint prior history slot")
	}
	return anchor, nil
}

func loadTriageSlot(h *things.History, index int) (map[string]json.RawMessage, bool, error) {
	items, _, err := h.Items(things.ItemsOptions{StartIndex: index})
	if err != nil {
		return nil, false, redactRequestURL(err)
	}
	slot := make(map[string]json.RawMessage)
	for _, item := range items {
		if item.ServerIndex != index {
			continue
		}
		raw, err := json.Marshal(item)
		if err != nil {
			return nil, false, err
		}
		slot[item.UUID] = raw
	}
	return slot, h.LoadedServerIndex > index, nil
}

func sameTriageCommit(want, got map[string]json.RawMessage) bool {
	fingerprint := triageCommitFingerprint(want)
	return fingerprint != "" && fingerprint == triageCommitFingerprint(got)
}

func triageCommitFingerprint(in map[string]json.RawMessage) string {
	raw, err := json.Marshal(in)
	if err != nil {
		return ""
	}
	var payload any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return ""
	}
	canonical, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return triageHash(canonical)
}

func mcpGuardedCreateHeading(req mcp.CallToolRequest, title string) *mcp.CallToolResult {
	project, err := requiredReadString(req, "project")
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	if err := validateUUID("project", project); err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	query := readQuery{Tool: "things_list_project_tasks", Filters: map[string]string{"project_uuid": project}, Order: "view-order-with-uuid-tiebreak"}
	record, err := guardedTriage(req, "create_heading", query, func(m mirrorReader) (triagePlan, error) {
		target, err := m.Task(project)
		if err != nil {
			return triagePlan{}, err
		}
		if target == nil || target.Type != things.TaskTypeProject || target.Status != things.TaskStatusPending || target.InTrash {
			return triagePlan{}, invalidInputf("project must exist and be open and outside Trash")
		}
		if err := refuseRepeating(target, "project"); err != nil {
			return triagePlan{}, err
		}
		if !triageCandidateWrites {
			return triagePlan{}, fmt.Errorf("not supported yet: guarded heading creation requires a verified create payload without rr")
		}
		envelope := headingCreateEnvelope(title, project)
		raw, err := json.Marshal(envelope.payload)
		if err != nil {
			return triagePlan{}, err
		}
		var payload map[string]json.RawMessage
		if err := json.Unmarshal(raw, &payload); err != nil {
			return triagePlan{}, err
		}
		delete(payload, "rr")
		envelope.payload = payload
		return triagePlan{UUID: envelope.id, Candidate: true, Items: []writeEnvelope{envelope}}, nil
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	return readTriageHeading(record, "created")
}

func readTriageState(record triageRecord, read func(readModel, readRevisionState) error) error {
	if _, err := mirror.SyncNow(); err != nil {
		return err
	}
	return mirror.withRead(func(r readModel, s readRevisionState) error {
		if triageHash([]byte(s.Identity.key)) != record.History {
			return fmt.Errorf("account history changed")
		}
		return read(r, s)
	})
}

func readTriageHeading(record triageRecord, status string) *mcp.CallToolResult {
	id := record.UUID
	var result taskOutput
	var headingOrder []string
	type placement struct {
		UUID      string `json:"uuid"`
		ProjectID string `json:"project_id"`
		HeadingID string `json:"heading_id,omitempty"`
		Index     int    `json:"index"`
	}
	var moved []placement
	err := readTriageState(record, func(r readModel, s readRevisionState) error {
		task, err := r.Task(id)
		if err != nil {
			return err
		}
		if task == nil || task.Type != things.TaskTypeHeading {
			return fmt.Errorf("heading missing")
		}
		result, err = formatTaskDetail(r, task)
		if err != nil {
			return err
		}
		result.Version, err = makeReadRevision(s, triageHeadingQuery(id))
		if err != nil {
			return err
		}
		if result.ProjectID != "" {
			siblings, err := r.mirror.HeadingsInProject(result.ProjectID, allTriageItems)
			if err != nil {
				return err
			}
			siblings, err = r.withoutInheritedTrash(siblings)
			if err != nil {
				return err
			}
			orderReadTasks(siblings)
			for _, sibling := range siblings {
				headingOrder = append(headingOrder, sibling.UUID)
			}
		}
		var transferred []*things.Task
		for uuid, raw := range record.Items {
			if uuid == id {
				continue
			}
			var want struct {
				P struct {
					Project []string `json:"pr"`
					Heading []string `json:"agr"`
				} `json:"p"`
			}
			if err := json.Unmarshal(raw, &want); err != nil {
				return err
			}
			member, err := r.Task(uuid)
			if err != nil {
				return err
			}
			if member == nil || member.InTrash || len(member.ParentTaskIDs) != 1 ||
				!slices.Equal(member.ParentTaskIDs, want.P.Project) || !slices.Equal(member.ActionGroupIDs, want.P.Heading) {
				return fmt.Errorf("task %s is no longer in the intended destination", uuid)
			}
			transferred = append(transferred, member)
		}
		orderReadTasks(transferred)
		for _, member := range transferred {
			moved = append(moved, placement{UUID: member.UUID, ProjectID: member.ParentTaskIDs[0], Index: member.Index})
			if len(member.ActionGroupIDs) > 0 {
				moved[len(moved)-1].HeadingID = member.ActionGroupIDs[0]
			}
		}
		return nil
	})
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("write confirmed for %s; read-back failed: %v", id, err))
	}
	if status == "trashed" && result.TrashSource != "direct" {
		return mcp.NewToolResultError(fmt.Sprintf("write confirmed for %s; heading no longer directly in Trash", id))
	}
	return boundedReadResult(struct {
		Status       string      `json:"status"`
		UUID         string      `json:"uuid"`
		Title        string      `json:"title"`
		Heading      taskOutput  `json:"heading"`
		HeadingOrder []string    `json:"heading_order"`
		Moved        []placement `json:"moved_tasks,omitempty"`
	}{status, id, result.Title, result, headingOrder, moved})
}
