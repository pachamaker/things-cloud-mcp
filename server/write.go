package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"log"
	"net/http"
	"strings"
	gosync "sync"
	"time"

	thingscloud "github.com/arthursoares/things-cloud-sdk"
	"github.com/google/uuid"

	"github.com/pachamaker/things-cloud-mcp/domain/civil"
)

// historyMu serializes all write operations against the checked ancestor
// to prevent concurrent LatestServerIndex races.
var historyMu gosync.Mutex

// ---------------------------------------------------------------------------
// Wire-format types (no omitempty — Things expects all fields on creates)
// ---------------------------------------------------------------------------

type wireNote struct {
	TypeTag  string `json:"_t"`
	Checksum int64  `json:"ch"`
	Value    string `json:"v"`
	Type     int    `json:"t"`
}

type wireExtension struct {
	Sn      map[string]any `json:"sn"`
	TypeTag string         `json:"_t"`
}

type writeEnvelope struct {
	id      string
	action  int
	kind    string
	payload any
}

func (w writeEnvelope) UUID() string { return w.id }

func (w writeEnvelope) MarshalJSON() ([]byte, error) {
	raw, err := json.Marshal(struct {
		T int    `json:"t"`
		E string `json:"e"`
		P any    `json:"p"`
	}{w.action, w.kind, w.payload})
	if err != nil {
		return nil, err
	}
	// The SDK passes Task6 through. Check the actual JSON, including map
	// updates, before the SDK can submit it. Null clears a rule on modify.
	var wire struct {
		P map[string]json.RawMessage `json:"p"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, err
	}
	p := wire.P
	create, typed := w.payload.(ordinaryCreate)
	if typed {
		if w.action != 0 || w.kind != "Task6" || create.id != w.id || !isBase58UUID(w.id) ||
			create.Rr != nil || len(p) != 34 || string(p["rr"]) != "null" || !ordinaryCreateMarkers(p) {
			return nil, errors.New("refusing unsafe task create")
		}
	} else if triageCandidateWrites && w.action == 0 && w.kind == "Task6" && string(p["tp"]) == "2" && p["rr"] == nil {
		// The offline guarded-heading experiment omits rr from its wire data.
		if len(p) != 33 || !ordinaryCreateMarkers(p) {
			return nil, errors.New("refusing unsafe candidate heading")
		}
	} else {
		if w.action == 0 && (w.kind == "Task6" || w.kind == "Task7") {
			return nil, errors.New("refusing unverified task create")
		}
		for _, key := range []string{"rr", "rt", "rp", "icsd", "acrd", "icc", "lt"} {
			// Checklist items have their own lt default, independent of Task6.
			if key == "lt" && w.kind == "ChecklistItem3" && w.action == 0 && string(p[key]) == "false" {
				continue
			}
			if _, ok := p[key]; ok {
				return nil, fmt.Errorf("refusing recurrence field %s", key)
			}
		}
	}
	return raw, nil
}

// Bind the create exception to the generated ID. A caller-supplied ID,
// sparse patch or stored request must never inherit it.
type ordinaryCreate struct {
	taskCreatePayload
	id string
}

func newOrdinaryCreate(p taskCreatePayload) writeEnvelope {
	id := generateUUID()
	return writeEnvelope{id: id, action: 0, kind: "Task6", payload: ordinaryCreate{p, id}}
}

func ordinaryCreateMarkers(p map[string]json.RawMessage) bool {
	switch string(p["tp"]) {
	case "0", "1", "2":
	default:
		return false
	}
	return string(p["rp"]) == "null" &&
		string(p["rt"]) == "[]" && string(p["icsd"]) == "null" && string(p["acrd"]) == "null" &&
		string(p["icc"]) == "0" && string(p["lt"]) == "false"
}

type taskCreatePayload struct {
	Tp   int              `json:"tp"`
	Sr   *int64           `json:"sr"`
	Dds  *int64           `json:"dds"`
	Rt   []string         `json:"rt"`
	Rmd  *int64           `json:"rmd"`
	Ss   int              `json:"ss"`
	Tr   bool             `json:"tr"`
	Dl   []string         `json:"dl"`
	Icp  bool             `json:"icp"`
	St   int              `json:"st"`
	Ar   []string         `json:"ar"`
	Tt   string           `json:"tt"`
	Do   int              `json:"do"`
	Lai  *int64           `json:"lai"`
	Tir  *int64           `json:"tir"`
	Tg   []string         `json:"tg"`
	Agr  []string         `json:"agr"`
	Ix   int              `json:"ix"`
	Cd   float64          `json:"cd"`
	Lt   bool             `json:"lt"`
	Icc  int              `json:"icc"`
	Md   *float64         `json:"md"`
	Ti   int              `json:"ti"`
	Dd   *int64           `json:"dd"`
	Ato  *int             `json:"ato"`
	Nt   wireNote         `json:"nt"`
	Icsd *int64           `json:"icsd"`
	Pr   []string         `json:"pr"`
	Rp   *string          `json:"rp"`
	Acrd *int64           `json:"acrd"`
	Sp   *float64         `json:"sp"`
	Sb   int              `json:"sb"`
	Rr   *json.RawMessage `json:"rr"`
	Xx   wireExtension    `json:"xx"`
}

var errInvalidInput = errors.New("invalid input")

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func emptyNote() wireNote {
	return wireNote{TypeTag: "tx", Checksum: 0, Value: "", Type: 1}
}

func noteChecksum(s string) int64 {
	return int64(crc32.ChecksumIEEE([]byte(s)))
}

func textNote(s string) wireNote {
	return wireNote{TypeTag: "tx", Checksum: noteChecksum(s), Value: s, Type: 1}
}

func defaultExtension() wireExtension {
	return wireExtension{Sn: map[string]any{}, TypeTag: "oo"}
}

func invalidInputf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errInvalidInput, fmt.Sprintf(format, args...))
}

func isInvalidInput(err error) bool {
	return errors.Is(err, errInvalidInput)
}

// isBase58UUID accepts canonical Base58 encodings of 16 bytes (upstream
// ValidateUUID) with the 21-22 characters Things emits; native IDs may start
// with '1' (docs/protocol/things-cloud.md, "Identifiers", KI-26).
func isBase58UUID(id string) bool {
	return len(id) >= 21 && len(id) <= idLength && thingscloud.ValidateUUID(id) == nil
}

func validateUUID(name, id string) error {
	if !isBase58UUID(id) {
		return invalidInputf("%s must be a Things Base58 UUID", name)
	}
	return nil
}

func validateOptionalUUID(name, id string) error {
	if id == "" || id == "none" {
		return nil
	}
	return validateUUID(name, id)
}

func parseUUIDList(name, raw string) ([]string, error) {
	if raw == "" {
		return []string{}, nil
	}
	parts := strings.Split(raw, ",")
	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if err := validateUUID(name, id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func validateUUIDSlice(name string, ids []string) ([]string, error) {
	if ids == nil {
		return []string{}, nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		if err := validateUUID(name, trimmed); err != nil {
			return nil, err
		}
		out = append(out, trimmed)
	}
	return out, nil
}

const (
	idLength   = 22
	maxIDDraws = 64
)

// generateUUID panics if the system random source fails, like uuid.New.
func generateUUID() string {
	id, err := newIDFromReader(rand.Reader)
	if err != nil {
		panic(err)
	}
	return id
}

// newIDFromReader redraws until the first byte is non-zero and the encoding
// is 22 characters. Upstream EncodeUUID pads a leading zero byte with '1',
// which was reported to crash Things (KI-26); 21-character encodings are
// redrawn too, so generated IDs never sit near either edge. About 3% of
// draws are rejected, so maxIDDraws failures in a row mean a broken source.
func newIDFromReader(r io.Reader) (string, error) {
	for i := 0; i < maxIDDraws; i++ {
		u, err := uuid.NewRandomFromReader(r)
		if err != nil {
			return "", fmt.Errorf("generate identifier: %w", err)
		}
		if u[0] == 0 {
			continue
		}
		if id := thingscloud.EncodeUUID(u); len(id) == idLength {
			return id, nil
		}
	}
	return "", fmt.Errorf("generate identifier: no safe draw in %d attempts", maxIDDraws)
}

// syncForWrite syncs before a write's preconditions, and checks the
// account's history unless a check ran within the last minute (KI-28).
func syncForWrite() error {
	if _, err := mirror.SyncForWrite(); err != nil {
		log.Printf("[SYNC] pre-write sync failed: %v", err)
		return err
	}
	return nil
}

// syncAfterWrite syncs after a write to refresh local state.
// Errors are logged but not returned (best-effort refresh).
func syncAfterWrite() {
	if _, err := mirror.SyncNow(); err != nil {
		log.Printf("[SYNC] post-write refresh failed: %v", err)
	}
}

func nowTs() float64 {
	return float64(time.Now().UnixNano()) / 1e9
}

// parseDeadline reads a YYYY-MM-DD deadline; today is allowed, earlier days
// are not.
func parseDeadline(raw string, today civil.Date) (int64, error) {
	d, err := civil.Parse(raw)
	if err != nil {
		return 0, invalidInputf("deadline must be YYYY-MM-DD format, got: %s", raw)
	}
	if d.Before(today) {
		return 0, invalidInputf("deadline cannot be in the past")
	}
	return d.Wire(), nil
}

// ---------------------------------------------------------------------------
// Fluent update builder
// ---------------------------------------------------------------------------

type taskUpdate struct {
	fields map[string]any
}

func newTaskUpdate() *taskUpdate {
	return &taskUpdate{fields: map[string]any{
		"md": nowTs(),
	}}
}

func (u *taskUpdate) title(s string) *taskUpdate {
	u.fields["tt"] = s
	return u
}

func (u *taskUpdate) note(text string) *taskUpdate {
	u.fields["nt"] = textNote(text)
	return u
}

func (u *taskUpdate) clearNote() *taskUpdate {
	u.fields["nt"] = emptyNote()
	return u
}

func (u *taskUpdate) status(ss int) *taskUpdate {
	u.fields["ss"] = ss
	return u
}

func (u *taskUpdate) stopDate(ts float64) *taskUpdate {
	u.fields["sp"] = ts
	return u
}

func (u *taskUpdate) trash(b bool) *taskUpdate {
	u.fields["tr"] = b
	return u
}

func (u *taskUpdate) schedule(st int, sr, tir any) *taskUpdate {
	u.fields["st"] = st
	u.fields["sr"] = sr
	u.fields["tir"] = tir
	return u
}

func (u *taskUpdate) deadline(dd int64) *taskUpdate {
	u.fields["dd"] = dd
	return u
}

func (u *taskUpdate) clearDeadline() *taskUpdate {
	u.fields["dd"] = nil
	return u
}

func (u *taskUpdate) project(uuid string) *taskUpdate {
	u.fields["pr"] = []string{uuid}
	return u
}

func (u *taskUpdate) area(uuid string) *taskUpdate {
	u.fields["ar"] = []string{uuid}
	return u
}

func (u *taskUpdate) clearArea() *taskUpdate {
	u.fields["ar"] = []string{}
	return u
}

func (u *taskUpdate) tags(uuids []string) *taskUpdate {
	u.fields["tg"] = uuids
	return u
}

func (u *taskUpdate) build() map[string]any {
	return u.fields
}

// ---------------------------------------------------------------------------
// Task write inputs
// ---------------------------------------------------------------------------

// CreateTaskRequest holds the inputs for creating a task.
type CreateTaskRequest struct {
	Title      string   `json:"title"`
	Note       string   `json:"note,omitempty"`
	When       string   `json:"when,omitempty"`        // today, anytime, someday, inbox, YYYY-MM-DD
	Deadline   string   `json:"deadline,omitempty"`    // YYYY-MM-DD
	Project    string   `json:"project,omitempty"`     // project UUID
	Heading    string   `json:"heading,omitempty"`     // heading UUID (infers project)
	ParentTask string   `json:"parent_task,omitempty"` // parent task UUID (for subtasks)
	TagNames   []string `json:"tag_names,omitempty"`
	Tags       string   `json:"tags,omitempty"`   // comma-separated tag UUIDs
	Repeat     string   `json:"repeat,omitempty"` // always rejected, see rejectRepeat (KI-01)
}

// EditTaskRequest holds the inputs for editing a task.
type EditTaskRequest struct {
	UUID       string   `json:"uuid"`
	Title      string   `json:"title,omitempty"`
	Note       string   `json:"note,omitempty"`
	When       string   `json:"when,omitempty"`
	Deadline   string   `json:"deadline,omitempty"`
	Project    string   `json:"project,omitempty"`
	Heading    string   `json:"heading,omitempty"`
	ParentTask string   `json:"parent_task,omitempty"`
	Area       string   `json:"area,omitempty"`
	TagNames   []string `json:"tag_names,omitempty"`
	Tags       string   `json:"tags,omitempty"`
	Repeat     string   `json:"repeat,omitempty"` // always rejected, see rejectRepeat (KI-01)
}

// ---------------------------------------------------------------------------
// Repeat rule builder
// ---------------------------------------------------------------------------

// neverendingRepeatYear is the year of Things' "never" sentinel date (4001-01-01, KI-04).
const neverendingRepeatYear = 4001

// rejectRepeat refuses every non-empty repeat value, "none" included: clearing
// a rule still writes rr onto an item that may be a repeating template or
// instance, which can corrupt Things clients (KI-01, incident 2026-08-18).
func rejectRepeat(repeat string) error {
	if repeat == "" {
		return nil
	}
	return invalidInputf("the 'repeat' parameter is not supported (KI-01): recurrence writes, including repeat:\"none\", can corrupt Things on macOS and iOS. Omit 'repeat' and set up or remove recurrence in the Things app")
}

// buildRepeatRule builds a RepeaterConfiguration JSON from a repeat string.
// It is not wired into any write path: recurrence writes are forbidden (KI-01).
// Formats: "daily", "weekly", "monthly", "yearly", "every N days/weeks/months/years"
// Optional end date: append "until YYYY-MM-DD".
// Append " after completion" for repeat-after-completion mode (tp=1).
// Returns nil if repeat is empty.
func buildRepeatRule(repeat string, refDate time.Time) (*json.RawMessage, error) {
	if repeat == "" || repeat == "none" {
		return nil, nil
	}

	s := strings.ToLower(strings.TrimSpace(repeat))

	afterCompletion := 0
	var endTs *int64
	for {
		changed := false

		if strings.HasSuffix(s, " after completion") {
			afterCompletion = 1
			s = strings.TrimSpace(strings.TrimSuffix(s, " after completion"))
			changed = true
		}

		if idx := strings.LastIndex(s, " until "); idx != -1 {
			dateStr := strings.TrimSpace(s[idx+len(" until "):])
			endDate, err := time.Parse("2006-01-02", dateStr)
			if err != nil {
				return nil, fmt.Errorf("invalid repeat end date: %s (use YYYY-MM-DD)", dateStr)
			}
			ts := endDate.UTC().Unix()
			endTs = &ts
			s = strings.TrimSpace(s[:idx])
			changed = true
		}

		if !changed {
			break
		}
	}
	if s == "" {
		return nil, fmt.Errorf("invalid repeat: missing base recurrence format")
	}

	var fu int64
	var fa int64 = 1

	switch s {
	case "daily", "every day":
		fu = 16
	case "weekly", "every week":
		fu = 256
	case "monthly", "every month":
		fu = 8
	case "yearly", "every year":
		fu = 4
	default:
		// Try "every N unit(s)" pattern
		var n int
		var unit string
		if _, err := fmt.Sscanf(s, "every %d %s", &n, &unit); err == nil && n > 0 {
			fa = int64(n)
			unit = strings.TrimSuffix(unit, "s")
			switch unit {
			case "day":
				fu = 16
			case "week":
				fu = 256
			case "month":
				fu = 8
			case "year":
				fu = 4
			default:
				return nil, fmt.Errorf("unknown repeat unit: %s", unit)
			}
		} else {
			return nil, fmt.Errorf("unrecognized repeat format: %s", repeat)
		}
	}

	ref := time.Date(refDate.Year(), refDate.Month(), refDate.Day(), 0, 0, 0, 0, time.UTC)
	srTs := ref.Unix()
	edTs := time.Date(neverendingRepeatYear, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()
	if endTs != nil {
		if *endTs < srTs {
			return nil, fmt.Errorf("repeat end date must be on or after start date")
		}
		edTs = *endTs
	}

	// Build detail config based on frequency
	var of []map[string]any
	switch fu {
	case 16: // daily
		of = []map[string]any{{"dy": 0}}
	case 256: // weekly — repeat on ref date's weekday
		of = []map[string]any{{"wd": int(ref.Weekday())}}
	case 8: // monthly — repeat on ref date's day of month (0-indexed)
		of = []map[string]any{{"dy": ref.Day() - 1}}
	case 4: // yearly — repeat on ref date's month+day (0-indexed)
		of = []map[string]any{{"dy": ref.Day() - 1, "mo": int(ref.Month()) - 1}}
	}

	config := map[string]any{
		"ia":  srTs,
		"rrv": 4,
		"tp":  afterCompletion,
		"of":  of,
		"fu":  fu,
		"sr":  srTs,
		"fa":  fa,
		"rc":  0,
		"ts":  0,
		"ed":  edTs,
	}

	b, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("marshal repeat config: %w", err)
	}
	raw := json.RawMessage(b)
	return &raw, nil
}

// ---------------------------------------------------------------------------
// Core write operations (used by both HTTP handlers and MCP tools)
// ---------------------------------------------------------------------------

// useHistory points the writer at the account's history key: at startup and
// after a rebuild moved the mirror onto a new history (KI-28).
func useHistory(c *thingscloud.Client, key string) error {
	h := c.HistoryWithID(key)
	if err := h.Sync(); err != nil {
		return fmt.Errorf("failed to sync history: %w", redactRequestURL(err))
	}
	historyMu.Lock()
	history = h
	historyMu.Unlock()
	return nil
}

// KI-40: never advance the ancestor past the state used for validation.
func historyWrite(identity mirrorIdentity, env writeEnvelope) error {
	err := commitAtSnapshot(identity, env)
	// A conflict or lost response invalidates the pre-write freshness window.
	// Release historyMu first: mirror rebuilds acquire these locks in reverse.
	if err != nil && mirror != nil {
		mirror.invalidateReadWindow()
	}
	return err
}

func commitAtSnapshot(identity mirrorIdentity, env writeEnvelope) error {
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return fmt.Errorf("write conflict: account history changed; reread before retrying")
	}
	writer := *history
	err := writer.WriteAtAncestor(identity.cursor, env)
	if isConflictError(err) {
		return fmt.Errorf("write conflict: reread the target and references before retrying")
	}
	if err != nil {
		return fmt.Errorf("write outcome unknown; reread before retrying: %w", redactRequestURL(err))
	}
	return nil
}

func isConflictError(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *thingscloud.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == http.StatusConflict
	}
	// things-cloud-sdk v0.6.0 History.Write reports a rejected commit only as
	// the untyped error "Write failed: <status>" (histories.go:283).
	return strings.HasSuffix(err.Error(), "Write failed: 409")
}

// parseWhen interprets the when parameter. Returns (st, sr, tir, handled).
// For named values (today/anytime/someday/inbox/none) and YYYY-MM-DD dates.
// A future date goes to Upcoming (st=2); today's date or a past one goes to
// Today (st=1) with today's date. today is the owner's calendar day.
func parseWhen(when string, today civil.Date) (st int, sr, tir *int64, handled bool) {
	switch when {
	case "today":
		ts := today.Wire()
		return 1, &ts, &ts, true
	case "anytime":
		return 1, nil, nil, true
	case "someday":
		return 2, nil, nil, true
	case "inbox":
		return 0, nil, nil, true
	case "none", "":
		return -1, nil, nil, false
	default:
		d, err := civil.Parse(when)
		if err != nil {
			return -1, nil, nil, false
		}
		if d.After(today) {
			ts := d.Wire()
			return 2, &ts, nil, true
		}
		ts := today.Wire()
		return 1, &ts, &ts, true
	}
}

func createTask(req CreateTaskRequest) (string, error) {
	if err := rejectRepeat(req.Repeat); err != nil {
		return "", err
	}
	if err := validateOptionalUUID("project", req.Project); err != nil {
		return "", err
	}
	if req.Heading != "" {
		if err := validateUUID("heading", req.Heading); err != nil {
			return "", err
		}
	}
	if err := validateOptionalUUID("parent_task", req.ParentTask); err != nil {
		return "", err
	}
	tg, err := parseUUIDList("tags", req.Tags)
	if err != nil {
		return "", err
	}
	var headingProject string
	identity, err := writeMirror(func(m mirrorLookup) error {
		var resolveErr error
		tg, resolveErr = resolveWriteTags(m, tg, req.TagNames)
		if resolveErr != nil {
			return resolveErr
		}
		if err := checkRefs(m, taskRefs{Project: req.Project, ParentTask: req.ParentTask, Tags: tg}); err != nil {
			return err
		}
		if err := checkAncestry(m, "", req.ParentTask); err != nil {
			return err
		}
		var err error
		headingProject, err = resolveHeadingProject(m, req.Heading, req.Project, req.ParentTask, "")
		return err
	})
	if err != nil {
		return "", err
	}

	now := nowTs()

	today := ownerToday()
	var st int
	var sr, tir *int64
	var dd *int64

	if req.When != "" {
		s, r, t, ok := parseWhen(req.When, today)
		if !ok {
			return "", invalidInputf("invalid when value: %s (use today, anytime, someday, inbox, or YYYY-MM-DD)", req.When)
		}
		st, sr, tir = s, r, t
	} else {
		st = 0 // inbox
	}

	if req.Deadline != "" {
		ts, err := parseDeadline(req.Deadline, today)
		if err != nil {
			return "", err
		}
		dd = &ts
	}

	pr := []string{}
	if req.ParentTask != "" {
		pr = []string{req.ParentTask}
	} else if req.Project != "" {
		pr = []string{req.Project}
		if req.When == "" {
			st = 1
		}
	}

	agr := []string{}
	if req.Heading != "" {
		agr = []string{req.Heading}
		pr = []string{headingProject}
		if req.When == "" {
			st = 1
		}
	}

	nt := emptyNote()
	if req.Note != "" {
		nt = textNote(req.Note)
	}

	payload := taskCreatePayload{
		Tp: 0, Sr: sr, Dds: nil, Rt: []string{}, Rmd: nil,
		Ss: 0, Tr: false, Dl: []string{}, Icp: false, St: st,
		Ar: []string{}, Tt: req.Title, Do: 0, Lai: nil, Tir: tir,
		Tg: tg, Agr: agr, Ix: 0, Cd: now, Lt: false,
		Icc: 0, Md: nil, Ti: 0, Dd: dd, Ato: nil, Nt: nt,
		Icsd: nil, Pr: pr, Rp: nil, Acrd: nil, Sp: nil,
		Sb: 0, Rr: nil, Xx: defaultExtension(),
	}

	env := newOrdinaryCreate(payload)
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return env.id, nil
}

func completeTask(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkComplete(m, uuid) })
	if err != nil {
		return err
	}
	ts := nowTs()
	u := newTaskUpdate().status(3).stopDate(ts)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func trashTask(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	var heading bool
	identity, err := writeMirror(func(m mirrorLookup) error {
		task, err := trashTarget(m, uuid)
		if err == nil {
			heading = task.Type == thingscloud.TaskTypeHeading
		}
		return err
	})
	if err != nil {
		return err
	}
	u := newTaskUpdate().trash(true)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if heading {
		return trashEmptyHeading(env)
	}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func trashEmptyHeading(env writeEnvelope) error {
	var snapshot readRevisionState
	if err := mirror.withRead(func(r readModel, s readRevisionState) error {
		heading, err := trashTarget(r.mirror, env.id)
		if err != nil {
			return err
		}
		if heading.Type != thingscloud.TaskTypeHeading {
			return invalidInputf("object is no longer a heading")
		}
		snapshot = s
		return trashHeadingAt(env, s.Identity)
	}); err != nil {
		if errors.Is(err, errTriageConflict) {
			_, _ = mirror.SyncNow()
		}
		return err
	}
	if _, err := mirror.SyncNow(); err != nil {
		return fmt.Errorf("heading trash committed; read-back failed: %w", err)
	}
	if err := mirror.withRead(func(r readModel, s readRevisionState) error {
		if s.Identity.key != snapshot.Identity.key || s.Generation != snapshot.Generation {
			return fmt.Errorf("account history changed")
		}
		task, err := r.Task(env.id)
		if err != nil {
			return err
		}
		if task == nil || task.Type != thingscloud.TaskTypeHeading || !task.InTrash {
			return fmt.Errorf("heading not found in trash")
		}
		return nil
	}); err != nil {
		return fmt.Errorf("heading trash committed; read-back failed: %w", err)
	}
	return nil
}

func trashHeadingAt(env writeEnvelope, identity mirrorIdentity) error {
	historyMu.Lock()
	defer historyMu.Unlock()
	if history.ID != identity.key {
		return invalidInputf("account history changed; reread the heading before retrying")
	}
	// The ancestor must be the same cursor used to verify that the heading is empty.
	snapshot := *history
	snapshot.LatestServerIndex = identity.cursor
	err := snapshot.Write(env)
	if isConflictError(err) {
		return fmt.Errorf("%w: reread the heading before retrying", errTriageConflict)
	}
	if err != nil {
		return fmt.Errorf("heading trash outcome unknown; reread the heading before retrying: %w", redactRequestURL(err))
	}
	return nil
}

func editTask(req EditTaskRequest) error {
	if err := rejectRepeat(req.Repeat); err != nil {
		return err
	}
	if err := validateUUID("uuid", req.UUID); err != nil {
		return err
	}
	if err := validateOptionalUUID("project", req.Project); err != nil {
		return err
	}
	if req.Heading != "" {
		if err := validateUUID("heading", req.Heading); err != nil {
			return err
		}
	}
	if err := validateOptionalUUID("parent_task", req.ParentTask); err != nil {
		return err
	}
	if err := validateOptionalUUID("area", req.Area); err != nil {
		return err
	}
	tags, err := parseUUIDList("tags", req.Tags)
	if err != nil {
		return err
	}
	refs := taskRefs{Project: req.Project, ParentTask: req.ParentTask}
	if req.Area != "none" {
		refs.Area = req.Area
	}
	var headingProject string
	var wasInInbox, hadHeading bool
	identity, err := writeMirror(func(m mirrorLookup) error {
		task, err := requireActiveToDo(m, req.UUID)
		if err != nil {
			return err
		}
		tags, err = resolveWriteTags(m, tags, req.TagNames)
		if err != nil {
			return err
		}
		refs.Tags = tags
		wasInInbox = task.Schedule == thingscloud.TaskScheduleInbox
		hadHeading = len(task.ActionGroupIDs) > 0
		if err := checkRefs(m, refs); err != nil {
			return err
		}
		if err := checkAncestry(m, req.UUID, req.ParentTask); err != nil {
			return err
		}
		headingProject, err = resolveHeadingProject(m, req.Heading, req.Project, req.ParentTask, req.Area)
		return err
	})
	if err != nil {
		return err
	}

	today := ownerToday()
	u := newTaskUpdate()
	if req.Title != "" {
		u.title(req.Title)
	}
	if req.Note == "none" {
		u.clearNote()
	} else if req.Note != "" {
		u.note(req.Note)
	}
	if req.When == "none" {
		u.fields["sr"] = nil
		u.fields["tir"] = nil
	} else if req.When != "" {
		st, sr, tir, ok := parseWhen(req.When, today)
		if !ok {
			return invalidInputf("invalid when value: %s (use today, anytime, someday, inbox, none, or YYYY-MM-DD)", req.When)
		}
		u.schedule(st, sr, tir)
	}
	if req.Deadline == "none" {
		u.clearDeadline()
	} else if req.Deadline != "" {
		dd, err := parseDeadline(req.Deadline, today)
		if err != nil {
			return err
		}
		u.deadline(dd)
	}
	if req.Heading != "" {
		u.project(headingProject)
		u.fields["agr"] = []string{req.Heading}
		u.clearArea()
	} else if req.ParentTask != "" {
		u.project(req.ParentTask)
	} else if req.Project != "" {
		u.project(req.Project)
		if hadHeading {
			u.fields["agr"] = []string{}
		}
		if req.When == "" && wasInInbox {
			u.schedule(1, nil, nil)
		}
	}
	if req.Tags != "" || req.TagNames != nil {
		u.tags(tags)
	}
	if req.Area == "none" {
		u.clearArea()
	} else if req.Area != "" {
		u.area(req.Area)
	}
	env := writeEnvelope{id: req.UUID, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func moveTaskToToday(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := requireActiveToDo(m, uuid)
		return err
	})
	if err != nil {
		return err
	}
	today := ownerToday().Wire()
	u := newTaskUpdate().schedule(1, today, today)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func moveTaskToAnytime(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := requireActiveToDo(m, uuid)
		return err
	})
	if err != nil {
		return err
	}
	u := newTaskUpdate().schedule(1, nil, nil)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func moveTaskToSomeday(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := requireActiveToDo(m, uuid)
		return err
	})
	if err != nil {
		return err
	}
	u := newTaskUpdate().schedule(2, nil, nil)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func moveTaskToInbox(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := requireActiveToDo(m, uuid)
		return err
	})
	if err != nil {
		return err
	}
	u := newTaskUpdate().schedule(0, nil, nil)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func uncompleteTask(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkUncomplete(m, uuid) })
	if err != nil {
		return err
	}
	u := newTaskUpdate().status(0)
	u.fields["sp"] = nil
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func untrashTask(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkUntrash(m, uuid) })
	if err != nil {
		return err
	}
	u := newTaskUpdate().trash(false)
	env := writeEnvelope{id: uuid, action: 1, kind: "Task6", payload: u.build()}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func createArea(title string, tagUUIDs, names []string) (string, error) {
	areaUUID := generateUUID()
	validatedTags, err := validateUUIDSlice("tags", tagUUIDs)
	if err != nil {
		return "", err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		var err error
		validatedTags, err = resolveWriteTags(m, validatedTags, names)
		if err != nil {
			return err
		}
		return checkRefs(m, taskRefs{Tags: validatedTags})
	})
	if err != nil {
		return "", err
	}
	payload := map[string]any{
		"ix": 0,
		"tt": title,
		"tg": validatedTags,
		"xx": defaultExtension(),
	}
	env := writeEnvelope{id: areaUUID, action: 0, kind: "Area3", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return areaUUID, nil
}

func createTag(title, shorthand, parentUUID string) (string, error) {
	if err := validateOptionalUUID("parent", parentUUID); err != nil {
		return "", err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		if parentUUID == "" {
			return nil
		}
		return checkRefs(m, taskRefs{Tags: []string{parentUUID}})
	})
	if err != nil {
		return "", err
	}
	tagUUID := generateUUID()
	pn := []string{}
	if parentUUID != "" {
		pn = []string{parentUUID}
	}
	var sh any
	if shorthand != "" {
		sh = shorthand
	}
	payload := map[string]any{
		"ix": 0,
		"tt": title,
		"sh": sh,
		"pn": pn,
		"xx": defaultExtension(),
	}
	env := writeEnvelope{id: tagUUID, action: 0, kind: "Tag4", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return tagUUID, nil
}

func createHeading(title, projectUUID string) (string, error) {
	if err := validateUUID("project", projectUUID); err != nil {
		return "", err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkRefs(m, taskRefs{Project: projectUUID}) })
	if err != nil {
		return "", err
	}
	env := headingCreateEnvelope(title, projectUUID)
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return env.id, nil
}

func headingCreateEnvelope(title, projectUUID string) writeEnvelope {
	pr := []string{}
	if projectUUID != "" {
		pr = []string{projectUUID}
	}

	payload := taskCreatePayload{
		Tp: 2, Sr: nil, Dds: nil, Rt: []string{}, Rmd: nil,
		Ss: 0, Tr: false, Dl: []string{}, Icp: false, St: 1,
		Ar: []string{}, Tt: title, Do: 0, Lai: nil, Tir: nil,
		Tg: []string{}, Agr: []string{}, Ix: 0, Cd: nowTs(), Lt: false,
		Icc: 0, Md: nil, Ti: 0, Dd: nil, Ato: nil, Nt: emptyNote(),
		Icsd: nil, Pr: pr, Rp: nil, Acrd: nil, Sp: nil,
		Sb: 0, Rr: nil, Xx: defaultExtension(),
	}

	return newOrdinaryCreate(payload)
}

func createProject(title, note, when, deadline, areaUUID string) (string, error) {
	if err := validateOptionalUUID("area", areaUUID); err != nil {
		return "", err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkRefs(m, taskRefs{Area: areaUUID}) })
	if err != nil {
		return "", err
	}
	now := nowTs()
	today := ownerToday()

	var st int
	var sr, tir *int64
	var dd *int64

	switch when {
	case "today":
		st = 1
		ts := today.Wire()
		sr = &ts
		tir = &ts
	case "someday":
		st = 2
	case "anytime", "":
		st = 1 // projects default to anytime
	default:
		return "", invalidInputf("invalid when value for project: %s (use today, anytime, or someday)", when)
	}

	if deadline != "" {
		ts, err := parseDeadline(deadline, today)
		if err != nil {
			return "", err
		}
		dd = &ts
	}

	ar := []string{}
	if areaUUID != "" {
		ar = []string{areaUUID}
	}

	nt := emptyNote()
	if note != "" {
		nt = textNote(note)
	}

	payload := taskCreatePayload{
		Tp: 1, Sr: sr, Dds: nil, Rt: []string{}, Rmd: nil,
		Ss: 0, Tr: false, Dl: []string{}, Icp: false, St: st,
		Ar: ar, Tt: title, Do: 0, Lai: nil, Tir: tir,
		Tg: []string{}, Agr: []string{}, Ix: 0, Cd: now, Lt: false,
		Icc: 0, Md: nil, Ti: 0, Dd: dd, Ato: nil, Nt: nt,
		Icsd: nil, Pr: []string{}, Rp: nil, Acrd: nil, Sp: nil,
		Sb: 0, Rr: nil, Xx: defaultExtension(),
	}

	env := newOrdinaryCreate(payload)
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return env.id, nil
}

// ---------------------------------------------------------------------------
// Checklist item operations
// ---------------------------------------------------------------------------

func createChecklistItem(title, taskUUID string) (string, error) {
	if err := validateUUID("task_uuid", taskUUID); err != nil {
		return "", err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := requireActiveToDo(m, taskUUID)
		return err
	})
	if err != nil {
		return "", err
	}
	itemUUID := generateUUID()
	now := nowTs()
	payload := map[string]any{
		"tt": title,
		"ts": []string{taskUUID},
		"ix": 0,
		"cd": now,
		"md": nil,
		"ss": 0,
		"sp": nil,
		"lt": false,
		"xx": defaultExtension(),
	}
	env := writeEnvelope{id: itemUUID, action: 0, kind: "ChecklistItem3", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return "", err
	}
	syncAfterWrite()
	return itemUUID, nil
}

func completeChecklistItem(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkChecklistStatus(m, uuid, thingscloud.TaskStatusCompleted) })
	if err != nil {
		return err
	}
	ts := nowTs()
	payload := map[string]any{
		"md": ts,
		"ss": 3,
		"sp": ts,
	}
	env := writeEnvelope{id: uuid, action: 1, kind: "ChecklistItem3", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func uncompleteChecklistItem(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error { return checkChecklistStatus(m, uuid, thingscloud.TaskStatusPending) })
	if err != nil {
		return err
	}
	payload := map[string]any{
		"md": nowTs(),
		"ss": 0,
		"sp": nil,
	}
	env := writeEnvelope{id: uuid, action: 1, kind: "ChecklistItem3", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

func deleteChecklistItem(uuid string) error {
	if err := validateUUID("uuid", uuid); err != nil {
		return err
	}
	identity, err := writeMirror(func(m mirrorLookup) error {
		_, err := findChecklistItem(m, uuid)
		return err
	})
	if err != nil {
		return err
	}
	// Delete via Tombstone2
	tombUUID := generateUUID()
	payload := map[string]any{
		"dloid": uuid,
		"dld":   nowTs(),
	}
	env := writeEnvelope{id: tombUUID, action: 0, kind: "Tombstone2", payload: payload}
	if err := historyWrite(identity, env); err != nil {
		return err
	}
	syncAfterWrite()
	return nil
}

// Ensure writeEnvelope implements Identifiable
var _ thingscloud.Identifiable = writeEnvelope{}
