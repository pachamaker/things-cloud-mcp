# Known Issues Register

Single source of truth for open defects, their root causes, and the fix direction.
Every issue has a stable ID (`KI-NN`). Reference it in branch names, commits, PRs
and tests (e.g. `TestTasksInToday_KI02_StaleStartDate`).

Status values: `open` · `in-progress` · `fixed (commit)` · `wontfix`.
Evidence values: `confirmed` (reproduced or visible in code) · `likely` (strong
signal, needs verification against a real Things client) · `hypothesis`.

Last full review: 2026-10-10 (baseline commit `3164e8a`). Updated 2026-10-11 for the
upstream SDK migration (ADR-0001): file references now point to `server/` or to the
`arthursoares/things-cloud-sdk` v0.6.0 dependency ("SDK `file.go`").

## How issues map to the operator workarounds

The maintainer's assistant instructions currently carry workarounds for this server.
Each one is a symptom of an issue below. When an issue is fixed, the matching
workaround can be deleted.

| Workaround the assistant follows today | Root issue |
|---|---|
| Never pass `repeat` — it corrupts Things on macOS/iOS (incident 2026-08-18) | KI-01 |
| `things_list_today` is incomplete; always also call `things_list_upcoming` | KI-25 (fixed by the SDK migration), KI-02, KI-03 |
| Between 00:00 and 03:00 MSK the server's "today" is still yesterday | KI-03 (fixed; delete once the deployment sets `THINGS_TIMEZONE=Europe/Moscow`) |
| `deadline = 4001-01-01` means "no deadline" | KI-04 (fixed; delete once the deployment runs this version) |
| Don't trust `status` in lists; filter `status == "open"` yourself | KI-05 |
| Create → list → edit one by one; batch update fails on the first unsynced ID | KI-06 |
| Use only existing tags | KI-12 |

## Recently merged changes

| PR | Merged | Effect on this register |
|---|---|---|
| [#1](https://github.com/pachamaker/things-cloud-mcp/pull/1) Today, Someday, Upcoming per Things rules | 2026-10-10 (`f79b05e`) | KI-02 core rules (things.py three-set Today, incl. `st=2` with start date ≤ today), KI-04 (sentinel hidden in output), KI-05 (canceled excluded). Still UTC (KI-03); no `dds`, evening, projects in Today, template hiding |
| [#2](https://github.com/pachamaker/things-cloud-mcp/pull/2) Reject every `repeat` value | 2026-10-10 (`7aa1009`) | KI-01 mitigated on all write surfaces, incl. `repeat: "none"`; details in [`known-issues/repeat-disabled.md`](known-issues/repeat-disabled.md) |
| [#3](https://github.com/pachamaker/things-cloud-mcp/pull/3) 22-character Base58 IDs | 2026-10-10 (`c622fdb`) | KI-26 fixed on `main` |
| [#4](https://github.com/pachamaker/things-cloud-mcp/pull/4) Safety adapters over upstream SDK | 2026-10-10, into `spike-upstream-sdk`; on `main` with #6 | Upstream migration (ADR-0001 option B): sync gate + 429 backoff (KI-27), ID redraw (KI-26), no HTTP dumps from `DEBUG` (KI-09), cache under `DATA_DIR` (KI-16) |
| [#5](https://github.com/pachamaker/things-cloud-mcp/pull/5) Agent-facing documentation | 2026-10-10 (`8a0a7fc`) | This register, ADRs, `AGENTS.md`, architecture, protocol, roadmap |
| [#6](https://github.com/pachamaker/things-cloud-mcp/pull/6) Upstream SDK migration | 2026-10-10 (`15e5b6b`) | KI-25 fixed (SDK reads `Task7`), KI-02/KI-05 rules ported to `server/views.go`, KI-21 fixed for syncs, KI-23 resolved (CLI tools removed); `today_index_ref` no longer in tool output. Spike report: `docs/2026-10-10-upstream-sdk-spike.md` |
| [#7](https://github.com/pachamaker/things-cloud-mcp/pull/7) CI on GitHub Actions | 2026-10-10, into `spike-upstream-sdk`; on `main` with #8 | KI-15 fixed |
| [#8](https://github.com/pachamaker/things-cloud-mcp/pull/8) Go 1.26.9 toolchain, `govulncheck` in CI | 2026-10-10 (`fe8c3e2`) | KI-32 fixed; also brings #7 (KI-15) to `main` |
| [#9](https://github.com/pachamaker/things-cloud-mcp/pull/9) Sandbox e2e harness and workflow | 2026-10-10 (`c1cca5e`) | KI-34 harness and `e2e.yml` |
| [#10](https://github.com/pachamaker/things-cloud-mcp/pull/10) Hide the history key in transport errors | 2026-10-10 (`4eb6c4a`) | KI-35 fixed |
| [#12](https://github.com/pachamaker/things-cloud-mcp/pull/12) Docs: statuses after #5–#10 and the first e2e run | 2026-10-10 (`f788681`) | KI-15, KI-32, KI-35 marked fixed; KI-34 first CI run (main suite green, seed checks hit `429`, KI-27) |
| [#13](https://github.com/pachamaker/things-cloud-mcp/pull/13) Phase 0: safety before deploy | 2026-10-10 (`db23c5d`) | KI-08 (debug endpoints removed), KI-09, KI-10 (write preconditions), KI-11 (`things_smoke_test` removed), KI-16 phase 0, KI-33; read-only unless `ENABLE_WRITES=true` (ADR-0004) |
| [#14](https://github.com/pachamaker/things-cloud-mcp/pull/14) Fail skipped e2e runs in CI | 2026-10-10 (`a9bd5d3`) | KI-34: `THINGS_E2E_REQUIRE_RUN` turns a skipped sandbox run into a failure |
| [#15](https://github.com/pachamaker/things-cloud-mcp/pull/15) OAuth 2.1 for `/mcp` and `/api` | 2026-10-11 (`cab5b69`) | KI-07 fixed in code (resource server, ADR-0002); REST off by default, `API_KEY` removed |
| [#16](https://github.com/pachamaker/things-cloud-mcp/pull/16) Agent rules: English commits and PRs, open the PR once checks pass | 2026-10-11 (`499091a`) | `AGENTS.md` §10, ADR-0007 |
| [#17](https://github.com/pachamaker/things-cloud-mcp/pull/17) "Today" in the owner's timezone | 2026-10-11 (`b8838d0`) | KI-03 fixed when `THINGS_TIMEZONE` is set; `domain/civil` (ADR-0003) |
| [#18](https://github.com/pachamaker/things-cloud-mcp/pull/18) Sandbox harness follows `THINGS_TIMEZONE` | 2026-10-11, into `KI-03-owner-timezone`; on `main` with #19 | KI-34 |
| [#19](https://github.com/pachamaker/things-cloud-mcp/pull/19) Re-land #18 on `main` | 2026-10-11 (`d4f20fc`) | KI-34: the harness takes "today" and its midnight window from `THINGS_TIMEZONE` |
| [#20](https://github.com/pachamaker/things-cloud-mcp/pull/20) Distroless release image and GHCR workflow | 2026-10-11 (`b4d59d5`) | KI-16: `v*` tags publish a linux/amd64 + linux/arm64 image; `things-server healthcheck` |
| [#21](https://github.com/pachamaker/things-cloud-mcp/pull/21) Clear the 4001 sentinel on read, list to-dos under headings | 2026-10-11 (`a53bb30`) | KI-04 and KI-13 fixed in the read model |
| [#22](https://github.com/pachamaker/things-cloud-mcp/pull/22) Sandbox evidence for KI-13 | 2026-10-11 (`f94d387`) | KI-13 evidence confirmed |
| [#23](https://github.com/pachamaker/things-cloud-mcp/pull/23) Track the upstream `rr`/`rt` PR | 2026-10-11 (`e7dc8de`) | KI-05, KI-10 point at arthursoares#40 |
| [#24](https://github.com/pachamaker/things-cloud-mcp/pull/24) Explain seed tag mismatches | 2026-10-11 (`7fc9609`) | KI-34: seed checks name the cause of a tag mismatch; "Fixing seeds" table in `docs/testing/sandbox-e2e.md` |
| [#25](https://github.com/pachamaker/things-cloud-mcp/pull/25) Hide repeating templates and refuse writes to repeating items | 2026-10-22, into `KI-29-sdk-fork-skipped-tombstones`; on `main` with #34 | see #34 |
| [#26](https://github.com/pachamaker/things-cloud-mcp/pull/26) Capture the Things apps' writes for repeating to-dos | 2026-10-12 (`a97d16a`) | KI-01: first protocol §8 capture in `testdata/captures/`, protocol §5.3 rewritten from it; writing `rr` stays ⛔ |
| [#27](https://github.com/pachamaker/things-cloud-mcp/pull/27) Capture completing repeating instances | 2026-10-12 (`93d6cd8`) | KI-01: second capture (completing an instance, an app-generated instance) |
| [#28](https://github.com/pachamaker/things-cloud-mcp/pull/28) Release plan: Phase 1 before `v2.0.0`, Phase 3 in `v2.1.0` | 2026-10-22 (`805d9af`) | Roadmap releases |
| [#29](https://github.com/pachamaker/things-cloud-mcp/pull/29) Conformance harness for view classification | 2026-10-13 (`2c3a7f2`) | KI-02: things.py exporter, snapshot dump and `TestConformance_Snapshots` (ADR-0005); no snapshot committed yet |
| [#30](https://github.com/pachamaker/things-cloud-mcp/pull/30) Rebuild the mirror after an account reset | 2026-10-22 (`2a46817`) | KI-28 fixed (`server/mirror.go`); KI-29 located; new KI-37, KI-38 |
| [#31](https://github.com/pachamaker/things-cloud-mcp/pull/31) Dismissed deadlines and This Evening | 2026-10-22 (`e6000e6`) | KI-02: a dismissed deadline (`dds`) keeps a to-do out of Today; `evening: true` in `things_list_today` |
| [#32](https://github.com/pachamaker/things-cloud-mcp/pull/32) One combined SDK fork commit, log skipped tombstones | 2026-10-22 (`078ccae`) | KI-29 fixed for tombstones; `go.mod` replaces the SDK with `4d63f48` (arthursoares#40, #41, #42) |
| [#33](https://github.com/pachamaker/things-cloud-mcp/pull/33) Go 1.26.10 | 2026-10-22 (`ad5df1f`) | KI-32: GO-2026-6809 fixed |
| [#34](https://github.com/pachamaker/things-cloud-mcp/pull/34) Re-land #25 on `main` | 2026-10-22 (`545572e`) | KI-05: repeating templates hidden from every list; KI-01/KI-10: every write to a repeating template or instance refused; output marks `repeating` |

---

## Security audit follow-ups (2026-11-09)

The audit used synthetic data and local stubs. The open entries below still apply
to `main` at `8d25067`. The native Things client's response to the write integrity
cases has not been verified.

### KI-39 · Edits can create a cycle in the task hierarchy
- **Status:** fixed locally (TestKI39ParentChain) · **Evidence:** a local test saw an edit send a task's own ID
  as its parent. `checkRefs` checks the proposed parent's type and state without
  checking ancestry (`server/preconditions.go`, `server/write.go` `editTask`).
- **Proposed fix:** reject a proposed parent that is the target itself or one of its
  descendants. Check the parent chain in the mirror during the write precheck and
  stop safely if it contains an existing cycle.
- **Verification:** a self-reference and a two-task cycle each produce zero cloud
  commits. A valid move to an unrelated parent still succeeds.

### KI-40 · A write conflict can replay a stale payload
- **Status:** fixed locally (checked ancestor, no blind replay; fakecloud conflict test) · **Evidence:** a local test changed a referenced object between
  attempts. `historyWrite` retried the original payload at a newer ancestor index
  without rerunning its preconditions (`server/write.go`).
- **Proposed fix:** return an actionable conflict after the first `409`. The caller
  can refresh the affected task and its references before deciding whether to retry.
  Any future automatic retry must rebuild and validate the write against the same
  history state it uses for the new commit.
- **Verification:** if a referenced project moves to Trash between precheck and commit,
  Things Cloud receives exactly one commit attempt and the caller gets a conflict.
  Update the sandbox test that currently expects an automatic retry.

### KI-41 · MCP POST bodies have no application size limit
- **Status:** fixed locally (1 MiB, TestKI41RequestLimit) · **Evidence:** a local test with a read token sent an oversized
  body without `Content-Length`. The MCP library read it in full (`server/main.go`
  `newRouter`, `mcp-go` v0.44.0 `server/streamable_http.go`). With no upstream limit,
  large concurrent requests can exhaust memory.
- **Proposed fix:** bound POST bodies at `/mcp` before the MCP handler reads them and
  return HTTP `413` when a request exceeds the limit.
- **Verification:** over-limit requests with and without `Content-Length` return
  `413`. Normal MCP tool calls continue to work.

### KI-42 · Cached signing keys have no hard expiry during issuer outages
- **Status:** fixed locally (60 min refresh + 15 min grace, TestKI42HardExpiryAndRecovery) · **Evidence:** a fake clock and unavailable issuer showed that
  `jwksCache.lookup` still accepted an otherwise valid token with keys last fetched
  24 hours earlier (`server/auth.go`). This extends the time a compromised signing
  key can be used during an outage. JWT expiration checks still apply.
- **Proposed fix:** keep a bounded grace period for transient issuer failures and
  stop using cached keys past a hard age limit. Report issuer unavailability while
  the refresh fails and resume after a successful refresh.
- **Verification:** use a fake clock to check acceptance during the grace period,
  HTTP `503` after the limit, and recovery when fresh keys become available.

### KI-43 · Legacy REST credential verification returned account metadata
- **Status:** fixed on `main` in `ac3a284` ([#43](https://github.com/pachamaker/things-cloud-mcp/pull/43)).
  The REST API and its opt-in switch were removed. Keep REST disabled on older
  releases that still support it.
- **Verification:** `TestRouter_FormerRESTRoutesReturnNotFound` covers all 14 retired
  routes, including `/api/verify`. Standard CI and offline MCP read/write tests passed.

### KI-44 · Pinned Go toolchain fails the current vulnerability scan

- **Status:** fixed on main by [PR #46](https://github.com/pachamaker/things-cloud-mcp/pull/46) (2026-11-15), pending release.
- **Evidence:** baseline main (`a7a205e`) with Go 1.26.10 reports reachable
  [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859) in `net/http` via
  `govulncheck@v1.8.0`. The scanner identifies Go 1.26.11 as the fixed version.
- **Fix:** pin `toolchain go1.26.11` and update the Docker builder tag and
  multi-platform digest together. The minimum language version remains Go 1.25.0.
  CI installs the toolchain from `go.mod`.
- **Verification:** on Go 1.26.11, tidy/build/vet/race checks pass and
  `govulncheck@v1.8.0` reports zero reachable vulnerabilities. Docker verification
  details and the image digest are recorded in PR #46.
  A scanner result is dependency evidence, not a reproduced deployment exploit.

## P0 — Data safety and security

### KI-25 · `Task7` items are silently dropped (Things ≥ 3.23)
- **Status:** fixed by the upstream SDK migration (ADR-0001): the SDK reads `Task7` like
  `Task6`, rejects a batch with any other unknown `Task*` kind before touching the cache
  (the sync fails with `incomplete sync: unsupported task kind …`), and replays an old
  cache after the reader fix. `Settings5` and `Command*` still pass as unknown changes.
  The text below describes the embedded SDK · **Evidence:** confirmed (no `Task7` in the embedded SDK; upstream
  [arthursoares/things-cloud-sdk#29](https://github.com/arthursoares/things-cloud-sdk/issues/29),
  [wbopan/things-cloud-mcp#23](https://github.com/wbopan/things-cloud-mcp/issues/23))
- **Symptom:** tasks created or edited in current Things apps never appear in the
  mirror: Today/Inbox look incomplete, "sync lag" that never resolves, edits through
  the server fail or act on stale state, duplicates get created.
- **Root cause:** since Things 3.23 (released 19–21 Aug 2026 with the repeating to-dos
  overhaul) the apps write task events as entity kind `Task7`. `sync/process.go:63-80`
  only knows `Task6` and older; any other kind becomes an `UnknownChange` and the
  cursor advances past it, so the data is lost from the mirror for good (until a full
  resync with a fixed reader). A fresh account synced from a current iPhone was
  reported to contain only `Task7` items.
- **Also unhandled:** `Settings5`, `Command`/`Command3` (Mail to Things queue),
  legacy `Task2`/`Tag2`.
- **Fix direction:** read `Task7` (upstream treats its payload as Task6-compatible for
  reads), bump the schema to force a full resync, fail loudly (stop advancing the
  cursor) on truly unknown kinds, and explicitly skip known non-task kinds. Writing
  `Task7` stays out of scope until ADR-0004 evidence exists; upstream's
  [task7-write-policy.md](https://github.com/arthursoares/things-cloud-sdk/blob/main/docs/task7-write-policy.md)
  is the reference. Preferred route: adopt the upstream SDK (ADR-0001). The recurrence
  capture (`testdata/captures/recurrence-seeds-2026-10-11.json`) shows a current app
  writing creates and modifies of to-dos, templates and instances as `Task7`, with the
  same 34 create keys `taskCreatePayload` sends as `Task6`.

### KI-26 · ~1 in 256 created IDs is not decodable by Things
- **Status:** fixed: PR #3 on `main`; since the upstream SDK migration by the redraw
  adapter `newIDFromReader` in `server/write.go` (PR #4, byte 0 ≠ 0 and 22 characters),
  which replaced PR #3's `base58.go`; the SDK's `History.Write` also refuses
  non-canonical IDs · **Evidence:** confirmed in code (pre-fix `server/write.go:187-202`); failure
  mode documented upstream (arthursoares README "Base58 encoder bug corrupted about 1 in
  256 creates", [wbopan/things-cloud-mcp#30](https://github.com/wbopan/things-cloud-mcp/issues/30))
- **Symptom:** a create poisons the account history; every Things app crashes while
  decoding that item, on every launch.
- **Root cause:** `generateUUID` encodes the 16 random bytes as a big integer and drops
  leading zero bytes, so when the first byte is `0x00` the identifier decodes to fewer
  than 16 bytes. Padding with `1` (standard Base58) was also reported to crash the app
  ([ZhehanZhang fork](https://github.com/ZhehanZhang/things-cloud-mcp/commit/fad02af61c8006a0874b9207258ad17a5e982a94)).
- **Fix direction:** redraw until the natural encoding represents all 16 bytes (first
  byte ≠ 0; upstream/ZhehanZhang go further and redraw until exactly 22 characters);
  port upstream `base58.go` with its fuzz tests. Tighten `isBase58UUID` to the same rule.

### KI-01 · Recurrence (`repeat`) writes can corrupt Things clients
- **Status:** mitigated — every `repeat` value, incl. `none`, is rejected (PR #2,
  `7aa1009`); since [#34](https://github.com/pachamaker/things-cloud-mcp/pull/34) the mirror stores `rr`/`rt`
  (SDK fork, see below) and every write to a repeating template or instance is refused ·
  **Evidence:** confirmed (incident 2026-08-18, earlier crash 2026-02-16)
- **Symptom:** after creating/editing a task with `repeat`, Things on macOS and iOS
  misbehaves irreversibly.
- **Root cause:** `buildRepeatRule` (`server/write.go`) hand-assembled the `rr`
  object from guesses, and the write path put it on one visible to-do. Captures of the
  official app making two to-dos repeat and completing their instances now exist
  (`testdata/captures/recurrence-seeds-2026-10-11.json`,
  `recurrence-completion-2026-10-11.json`, protocol notes §5.3,
  [`known-issues/repeat-disabled.md`](known-issues/repeat-disabled.md)). Known gaps:
  - Things models repetition as a hidden *template* (`rr` set) plus *instances*
    (`rt: [template]`), confirmed by the capture: making a to-do repeat is one commit
    that creates the template and turns the existing to-do into instance 1. The server
    wrote `rr` onto an ordinary visible task, and `editTask` could bolt `rr` onto an
    existing task that already has instances, history, and device metadata.
  - `icsd` (instance creation start date), `icc`, `rt` were never set consistently with
    `rr`: the app's template carries `icsd` (a date) and `icc: 1`, its instance `rt`.
  - Completing an instance is `ss: 3`, `sp`, `md` on it, but for an after-completion
    series the app also sets the template's `acrd` and `tir` in the same commit;
    `completeTask` writes only the instance part. An instance the app generates is a copy
    of the template (`lt: true`), and the template then counts it (`icc`) and moves
    `icsd`/`tir`, all in one commit.
  - Detail encoding: the capture matches the encoder's weekly fixed rule (`wd` 0 for a
    Sunday, as Go's `time.Weekday`; one sample); for "after completion" the app sends
    `ia: 0` and `of: []`, the encoder a start date and a day. Monthly/yearly `dy`
    (written 0-based by the encoder) is still uncaptured.
  - SDK v0.6.0 never stores `rr` or `rt` (SDK `sync/store.go`; spike report §4 B4), so the server
    cannot even tell a template from an instance after the fact. Fixed in
    [arthursoares/things-cloud-sdk#40](https://github.com/arthursoares/things-cloud-sdk/pull/40);
    until it is released, `go.mod` replaces the SDK with the combined fork commit `4d63f48`
    (it also carries #41 and the KI-29 tombstone fix).
  - Things 3.23 (Aug 2026) overhauled repeating to-dos (early completion, exceptions,
    rule updates) and moved to `Task7` (KI-25), so the encoder targets an obsolete model.
  - Elsewhere, completing a recurring task through the cloud protocol destroyed it
    ([wbopan#5](https://github.com/wbopan/things-cloud-mcp/issues/5)); the official URL
    scheme also refuses to change when/deadline/completion of repeating to-dos.
- **Fix direction:** ADR-0004. Disable `repeat` on all surfaces (reject with a clear
  error, including `repeat: "none"`) until captured, sanitized payloads from the
  official client exist as fixtures and a sandbox-account round trip passes on
  Mac + iOS. Captures of creation, completion and an instance generated for an early
  completion exist; on-schedule generation, edits, fixed monthly/yearly rules and ending
  a repetition still need one (`repeat-disabled.md`). Persist `rr`/`rt`
  read-only first; refuse complete/move/schedule/edit on both templates and instances,
  as upstream does.
- **Refusal ([#34](https://github.com/pachamaker/things-cloud-mcp/pull/34)):** `server/preconditions.go`
  refuses complete, reopen, edit, the moves, trash and untrash of a repeating template or
  instance (to-do or project), and checklist writes on their items, with an invalid-input
  error naming the template; a template cannot be the `project` or `parent_task` of a new
  link (KI-10). Nothing is sent. Instances are refused too: completing one in an
  after-completion series also changes the template (`acrd`, `tir`), which `completeTask`
  does not write, and edits, moves and trash of instances are not captured (AGENTS.md
  rule 2). Tests: `TestPreconditions_KI01_RepeatingTargetsRefused`,
  `TestWrites_KI01_RepeatingSendsNothing`; the sandbox seed checks call the write tools on
  the seed templates and an instance and expect the refusal.

### KI-07 · `/mcp` has no authentication
- **Status:** fixed in code (`server/auth.go`) — not yet verified end to end with Pocket ID,
  Claude and ChatGPT (roadmap Phase 2) · **Evidence:** confirmed (`server/main.go:559-560`
  before the fix)
- **Symptom:** anyone who learns the URL can read and modify the whole task database.
- **Root cause:** OAuth was never implemented; the original Fly.io setup relied on an
  obscure hostname.
- **Fix:** ADR-0002 option B. The server is an OAuth 2.1 resource server: RFC 9728
  metadata at `/.well-known/oauth-protected-resource/mcp`, `401` with
  `WWW-Authenticate: Bearer resource_metadata=…` on `/mcp`, RFC 9068 JWT
  checks against the issuer's JWKS (`typ at+jwt`, `iss`, `aud` = `MCP_PUBLIC_URL`,
  `exp`/`nbf`, `sub` = `OAUTH_ALLOWED_SUBJECT`, optional `client_id` allowlist). Scopes:
  `things.read` for any request, `things.write` for write tools;
  `ENABLE_WRITES` stays the server-wide ceiling. Without OAuth settings the server starts
  only with `INSECURE_NO_AUTH_LOCAL_ONLY=true` and then listens on `127.0.0.1` and refuses
  non-loopback `Host`/`Origin` (DNS rebinding). `API_KEY` and the REST routes have been removed.
  Tests: `server/auth_test.go`, `server/auth_mcp_test.go` (local test issuer).

### KI-08 · Destructive debug endpoints ship in the production binary
- **Status:** fixed (phase 0) — every `/api/debug/*` route and the `DEBUG` variable are
  gone from the server; there is no account-surgery tool, the sandbox e2e cleanup covers
  test data · **Evidence:** confirmed (`server/main.go:463-557` before the fix)
- **Symptom:** with `DEBUG=true` and an `API_KEY`, one POST deletes the Things Cloud
  history (`/api/debug/delete-history`) or the whole Things account
  (`/api/debug/nuke-account`).
- **Fix direction:** remove from the server; keep account surgery in a separate CLI
  that requires interactive confirmation and a sandbox account.

### KI-09 · `DEBUG=true` logs the Things password
- **Status:** fixed for the server — it never sets the SDK's `Client.Debug` (PR #4) and
  has no debug mode since KI-08; `TestNewThingsClient_KI09_DebugEnvDoesNotDumpPassword`
  guards it · **Evidence:** confirmed (SDK `client.go:135-146`
  dumps full requests incl. `Authorization: Password <plaintext>` when `Debug` is set)
- **Remaining:** the SDK logs a full response dump (no request headers) when a commit is
  rejected (`histories.go:281-282`).
- **Fix direction:** upstream PR: redact `Authorization` and `password` fields in dumps,
  plus an injectable `http.Client`; a test that the secret never appears in output.

### KI-35 · Tool errors can echo the history key
- **Status:** fixed (PR #10, `4eb6c4a`) — tool results and log lines now read `write failed: Post
  "https://cloud.culturedcode.com/<redacted>": …` · **Evidence:** confirmed (sandbox
  harness offline self-test, 2026-10-11: a refused commit surfaced as the tool error below)
- **Symptom:** when a Things Cloud request fails below HTTP (timeout, DNS, refused
  connection), the tool result reads `write failed: Post
  "https://cloud.culturedcode.com/version/1/history/<key>/commit?…": …`, and reads give
  `pre-read sync failed: Get "…/history/<key>/items…"`. The same text goes to the log.
  History endpoints take no `Authorization` header (`docs/protocol/things-cloud.md` §1),
  so the key is a bearer capability for the whole task database, and the error lands in
  the LLM client's transcript.
- **Root cause:** the SDK's `http.Client` returns a `*url.Error` carrying the full URL;
  `historyWrite` and `syncForRead` (`server/write.go`) wrap it with `%w`, and the MCP
  handlers return `err.Error()`.
- **Fix:** `redactRequestURL` (`server/redact.go`) replaces the path
  and query of a `*url.Error` with `<redacted>`, keeping `Op`, the host and the cause,
  where SDK errors enter the server: the sync gate (reads and initial sync),
  `historyWrite` (pull, commit, re-sync after a 409) and the history pull in
  `connectThings`. `TestHistoryWrite_KI35_ErrorHidesHistoryKey` and its siblings in
  `server/redact_test.go` drive the MCP handlers through a refusing
  `http.DefaultTransport` and check the tool result and the log. The
  sandbox harness keeps its own redaction as a second layer.
- **Remaining:** errors of `client.Verify`/`OwnHistory`
  outside the sync gate (`failed to get history` at startup) can carry the
  account e-mail address, not the key.

### KI-10 · Writes are accepted for UUIDs that do not exist (or have the wrong type)
- **Status:** fixed except templates (phase 0) — every write syncs and resolves its
  target and references in the mirror first (`server/preconditions.go`): the target
  exists and is a to-do (trash/untrash also accept projects and headings, since `tr`
  is verified for every type); trashed to-dos are refused except by untrash; complete
  needs an open to-do, uncomplete a completed or canceled one; project, parent to-do,
  area, tags, heading project and checklist items must exist (a trashed project or
  parent is refused). A refused write sends nothing and returns an invalid-input error
  from the MCP tool. Side effect: `project: "none"` used to write `pr=["none"]` and is now
  refused · **Evidence:** confirmed (before the fix `server/write.go:650-852` validated
  only the Base58 shape)
- **Remaining:** SDK v0.6.0 does not store `rr`/`rt`, so repeating templates and
  instances are recognised only with the SDK fork ([#34](https://github.com/pachamaker/things-cloud-mcp/pull/34), until
  [arthursoares/things-cloud-sdk#40](https://github.com/arthursoares/things-cloud-sdk/pull/40)
  is released; refusals under KI-01). Checklist writes find the item
  by scanning every to-do's checklist (the SDK has no lookup by item UUID).
- **Symptom:** a hallucinated or mistyped UUID produces a modify-item for an unknown
  object in the cloud history. Clients receive a partial entity with no creation
  payload. `things_edit_task` can also modify a project, heading, or repeating
  template as if it were a plain task.
- **Fix direction:** ADR-0004 preconditions — every write first resolves the target in
  the mirror (exists, not deleted, expected `type`, not a template) and fails fast
  otherwise.

- **Cancellation:** `things_cancel_task` checks for an ordinary open to-do outside
  the trash, writes using the checked history ancestor and verifies `canceled`
  after sync. Replaying a cancellation requires no second commit. See the
  [observed Task7 shape](protocol/things-cloud.md#task-cancellation).

### KI-11 · `things_smoke_test` is exposed to the LLM
- **Status:** fixed (phase 0) — the tool is gone; the sandbox e2e harness (KI-34) is the
  write check, run only against the sandbox account · **Evidence:** confirmed (`server/mcp.go:1333` before the fix)
- **Symptom:** the model can run a create/edit/complete/trash cycle against the real
  account at any time; leaves trashed `[smoke-test]` tasks behind.
- **Fix direction:** move to an admin CLI / CI job against the sandbox account.

### KI-32 · The server is built with Go 1.25, which no longer gets security fixes
- **Status:** fixed (PR #8, `fe8c3e2`; patch bump to Go 1.26.10 on 2026-10-22, see
  below): `go.mod` keeps `go 1.25.0` as
  the minimum and pins `toolchain go1.26.10`, which `setup-go` installs in CI and a local
  `go` older than 1.26.10 switches to (`GOTOOLCHAIN=auto`); the `Dockerfile` builder is
  `golang:1.26.10-alpine`; the CI job `govulncheck` runs govulncheck v1.8.0 (which itself
  needs Go ≥ 1.26) and fails on reachable vulnerabilities (checked: exit 3 on go1.25.14). GO-2026-4514 stays: `buger/jsonparser` v1.1.2 is not a one-line fix
  but bundles parser rewrites (integer parsing, key lookup, `null` handling) that
  `mcp-go` v0.44.0 is not tested with, `Delete` is not reachable, and `mcp-go` v1.x
  (ADR-0002) no longer depends on `invopop/jsonschema` or `jsonparser` ·
  **Evidence:** confirmed (`govulncheck` v1.8.0, 2026-10-11 and 2026-10-22)
- **2026-10-22, GO-2026-6809:** a new standard-library advisory ("Distrust compromised
  intermediate certificates in crypto/x509"), found in `crypto/x509@go1.26.9` and fixed
  in go1.26.10, failed the `govulncheck` job on every PR: `serveWithGracefulShutdown`
  (`server/main.go`) calls `http.Server.ListenAndServe`, which reaches
  `x509.Certificate.Verify`. The fix is the patch bump: `toolchain go1.26.10` and the
  `golang:1.26.10-alpine` builder (index digest from Docker Hub). With Go 1.26.10 the scan
  reports no reachable vulnerability; GO-2026-4514 is still the only one imported but not
  called. The next Go patch advisory is fixed the same way.
- **Symptom:** with the newest Go 1.25 patch (1.25.14) `govulncheck ./...` reports 9
  standard-library vulnerabilities the server's code reaches (`net/http` HTTP/1 and
  HTTP/2 server and client, `net/textproto`, `crypto/tls`; GO-2026-6603 … GO-2026-6617),
  fixed only in Go 1.26.9. With Go 1.26.9 the scan reports none; the only remaining
  entry is GO-2026-4514 in `github.com/buger/jsonparser` v1.1.1 (indirect via
  `mcp-go` → `invopop/jsonschema`), imported but not called.
- **Root cause:** Go supports the two newest major releases (1.27 and 1.26 since
  August 2026). `Dockerfile` builds with `golang:1.25-alpine`; `go.mod` says `go 1.25.0`
  without a `toolchain` line, so CI (`setup-go` with `go-version-file: go.mod`) tests
  on Go 1.25.0.
- **Fix direction:** build and test with a supported release: a `toolchain go1.26.x`
  line in `go.mod` (`setup-go` reads it) and the matching `Dockerfile` base image; keep
  `go 1.25.0` as the minimum while the SDK allows it. Then add the `govulncheck` CI job
  (ADR-0007).

---

## P1 — Read correctness (the "Today is wrong" family)

### KI-02 · View classification does not match Things
- **Status:** in-progress — PR #1 (`f79b05e`) implements the things.py rules; the
  classifier compares civil dates in the owner's timezone (KI-03); templates are hidden
  ([#34](https://github.com/pachamaker/things-cloud-mcp/pull/34), KI-05); dismissed deadlines and This Evening are done ([#31](https://github.com/pachamaker/things-cloud-mcp/pull/31), below). Remaining: projects in Today,
  the move to `domain/view` (ADR-0005 decision 1), snapshots. Since the upstream SDK
  migration the rules live in `server/views.go` over SDK `State.AllTasks` (SDK `TasksIn*`
  are not used, spike report §4 B3) · **Evidence:** confirmed in code; exact Things rules
  `likely` (to be verified with the conformance harness, ADR-0005)
- **Fix (dismissed deadlines, This Evening):** the SDK fork commit `4d63f48` mirrors `sb`,
  `dds` and `tir` (from `9d70eb8`, proposed upstream as
  [arthursoares/things-cloud-sdk#41](https://github.com/arthursoares/things-cloud-sdk/pull/41)). A deadline on or before today puts a to-do without a
  start date in Today only while `dds` is null (§5.1; things.py `deadline_suppressed=False`).
  This Evening is Today ∩ `sb = 1`: `things_list_today` marks those to-dos
  `evening: true` and lists them after the main section, each section by today index;
  no other list carries the flag, and there is no filter parameter (the tool surface is
  ADR-0006's). Tests: `TestViews_KI02_DismissedDeadline`, `TestViews_KI02_ThisEvening`,
  `TestTasksInView_KI02_EveningLast`, `TestTodayTasksResult_KI02_EveningFlag`. Not yet
  checked against the Things app (no snapshot, no sandbox run).
- **Open questions** (for snapshots to answer, not to guess):
  - **`tir`** decides no view: neither §5.1 nor things.py, the harness's reference, reads
    it, and `TestViews_KI02_TodayIndexReferenceDate` pins that. No capture shows an open
    to-do with `tir` but no `sr`; whether the Things app lists one in Today is unknown. A
    snapshot holding one answers it (`input.json` records `wire.tir`). A deferred item
    with a future `tir` and no start date is a repeating template: hidden (KI-05), dated
    by that `tir` in Upcoming in v2.1.0 (KI-36).
  - **`dds`** counts as set or not, as things.py reads it. Whether the app compares it with
    the deadline, for example after a dismissed deadline is moved later and passes again,
    or clears it when the deadline changes, is unknown; `things_edit_task` changes `dd`
    and leaves `dds` as it is.
- **Conformance harness:** built (`docs/testing/conformance.md`): snapshots of the Things
  app's views (things.py over the app's database) and of the server's mirror, replayed by
  `TestConformance_Snapshots` in `go test ./...`. It compares This Evening and checks the
  mirror against history on `sb`, `dds` and `tir` too. The remaining gaps are listed there
  as known gaps (`conformanceKnownGaps`): projects not listed (KI-02), repeating templates
  and canceled to-dos in Logbook (KI-05). No snapshot is committed yet; the Phase 1 exit
  criterion needs three.
- The table below describes the baseline `3164e8a`, before PR #1.
- **Symptom:** `things_list_today` misses tasks the Things app shows in Today; they show
  up in Upcoming, Someday, or Anytime instead.
- **Root cause:** `sync/state.go:163-257` implements a narrower definition than Things:

  | Case | Things app (as modelled by things.py over the local DB) | This server today |
  |---|---|---|
  | `st=1`, start date = today | Today | Today |
  | `st=1`, start date in the past (put in Today yesterday, not done) | Today | **Anytime** |
  | `st=2`, start date ≤ today (scheduled date arrived, not yet "confirmed" by a client) | Today | **Someday** (after 00:00 UTC) or **Upcoming** (before) |
  | no start date, deadline ≤ today, deadline not suppressed (`dds` null) | Today | Anytime/Inbox |
  | project with `st=1` and today's date | Today | never (only `type = 0` is queried) |
  | `sb=1` ("This Evening") | Today, Evening section | Today, no evening flag |
  | repeating template (`rr` set) | hidden | listed as a normal task (see KI-05) |

  Upcoming/Someday also compare a date-only value (`sr` = midnight UTC) against the
  current instant (`now`) instead of comparing calendar dates.
- **Fix direction:** ADR-0005. One `ViewClassifier` in the domain layer operating on
  civil dates (KI-03), used by both SQL queries and change detection
  (`sync/detect.go:138-170`), verified against snapshots taken from a real Things
  database.

### KI-03 · "Today" is computed in UTC
- **Status:** fixed (branch `KI-03-owner-timezone`) for deployments that set
  `THINGS_TIMEZONE`; unset, the server keeps the UTC day and warns at startup ·
  **Evidence:** confirmed
- **Symptom:** for a user in Moscow (UTC+3), between 00:00 and 03:00 local time the
  server still thinks it is yesterday: Today shows yesterday's list, `when: "today"`
  writes yesterday's date, `deadline` validation rejects "today" as past.
- **Root cause:** Things stores day-precision fields (`sr`, `tir`, `dd`) as *midnight
  UTC of the user's local calendar date*. The server derives that calendar date from
  `time.Now().UTC()` instead of the user's timezone: `todayMidnightUTC` in
  `server/write.go` (also used by the view classifier in `server/readmodel.go`),
  `server/mcp.go` date parsing, `buildRepeatRule`'s `time.Now()`. Before the SDK
  migration also `sync/state.go` and `sync/detect.go`.
- **Fix direction:** ADR-0003. Configurable IANA timezone, a `Clock` interface, and a
  civil-date type for every day-precision value.
- **Fix:** `THINGS_TIMEZONE` (IANA name, checked at startup, zone data built in) and
  `domain/civil` (`Date`, `Clock`, `Today`, wire encoding as midnight UTC).
  `ownerToday()` (`server/today.go`) is taken once per request: the view classifier
  compares `sr`/`dd` as civil dates, `when` (`today`, `YYYY-MM-DD`), `things_move_to_today`
  and the deadline check use the owner's day, and `completed_after`/`completed_before`
  dates start at the owner's midnight. Tests: `TestToday_KI03`, `TestParseWhen_KI03_OwnerDay`,
  `TestParseDeadline_KI03_OwnerDay`, `TestViews_KI03_OwnerDay`. The sandbox harness reads
  `THINGS_TIMEZONE` the same way: its midnight skip window and the day the wire check
  expects follow the zone (branch `KI-34-harness-owner-timezone`; `TestSandboxNearMidnight`,
  `TestItemCivilToday`, `TestWriteFirewall_KI34_OwnerZone`).
- **Not done (ADR-0003 notes):** list responses do not report `today` yet (output shape,
  ADR-0006); the CI sandbox run does not set `THINGS_TIMEZONE`, so the owner's-zone paths
  run end to end only locally (`docs/testing/sandbox-e2e.md`, "CI"); `buildRepeatRule`
  is unwired and untouched (KI-01).

### KI-04 · Year-4001 sentinel leaks out as a real date
- **Status:** fixed ([#21](https://github.com/pachamaker/things-cloud-mcp/pull/21), `a53bb30`) · **Evidence:** confirmed for
  `rr.ed` (SDK `repeat.go`, `IsNeverending`); observed by the operator in `deadline`
- **Symptom:** tools return `deadline: "4001-01-01"`.
- **Root cause:** Things uses 4001-01-01 (`64092211200`) as "never". The mirror stores
  it verbatim; PR #1 hid it only in `formatTask`'s `deadline`, so REST responses,
  `scheduled_for` and the view rules still saw it (a deferred to-do with a sentinel
  start date was listed in Upcoming instead of Someday).
- **Fix:** `server/readmodel.go` clears every start date and deadline with year ≥ 4000
  on each task it reads from the mirror (`clearSentinels`), before view classification,
  pagination or output: every list and view, `things_list_completed`, and `things_get_task`.
  Completion dates are instants and stay as they are;
  `formatTask` applies the same rule to both day fields. Tests:
  `TestClearSentinels_KI04`, `TestReadModel_KI04_NoSentinelInAnyList`,
  `TestReadModel_KI04_NeverStartDateIsSomeday`,
  `TestReadModel_KI04_CompletedKeepsCompletionInstant`, `TestFormatTask_KI04_NoSentinelDates`.
- **Not done:** the SDK still stores the sentinel; write preconditions read the raw
  mirror, but check no dates. ADR-0003 decision 7 (`civil.FromWire`) waits for the
  server's own domain model.

### KI-05 · Lists contain non-actionable items; `status` is unreliable
- **Status:** partially fixed — canceled items excluded from open views (PR #1) and,
  since the SDK migration, from every open list in `server/readmodel.go`; repeating
  templates hidden ([#34](https://github.com/pachamaker/things-cloud-mcp/pull/34)); the empty-status case
  remains · **Evidence:** confirmed
- **Symptom:** list tools return items with `status: "canceled"` or an empty status, and
  occasionally repeating templates.
- **Root cause (embedded SDK):** every list query filtered `status != 3` only (`sync/state.go`), so
  canceled (`ss = 2`) items pass. `formatTask` leaves `status` empty for unknown values
  (`server/mcp.go:65-72`). Templates are indistinguishable because `rr` is not stored
  (KI-01).
- **Fix direction:** open views mean `status = 0 AND in_trash = 0 AND NOT template`;
  canceled items appear only in Logbook queries; unknown statuses become an explicit
  `"unknown"` and are logged.
- **Upstream:** [arthursoares/things-cloud-sdk#40](https://github.com/arthursoares/things-cloud-sdk/pull/40) (issue [#39](https://github.com/arthursoares/things-cloud-sdk/issues/39)) stores `rr`/`rt` in the
  SDK mirror and adds `Task.IsRepeatingTemplate()` / `IsRepeatingInstance()`. The sandbox
  seed checks confirm the gap on real data with v0.6.0: both repeating seed templates are
  listed in Someday.
- **Templates ([#34](https://github.com/pachamaker/things-cloud-mcp/pull/34), on the SDK fork until arthursoares#40 is
  released):** `openList` in `server/readmodel.go` drops every repeating template from
  the views, `things_list_all_tasks` (and so `things_search_tasks`), projects, project and
  area listings, closed items included or not. `things_get_task` and
  `things_list_completed` are unchanged. Task output gains `repeating: "template"` or
  `"instance"`. Tests: `TestReadModel_KI05_HidesRepeatingTemplates`,
  `TestFormatTask_KI05_RepeatingMarker`; the sandbox seed checks now fail when a template is
  listed or an open instance is not. Not handled: to-dos inside a repeating project's template (no evidence how
  Things stores them); the next occurrence the Things app shows in Upcoming (KI-36).

### KI-36 · Upcoming lacks the next occurrence of repeating to-dos
- **Status:** open, planned for v2.1.0 (owner decision 2026-10-12: v2.0.0 keeps
  templates hidden in every list, Upcoming included) · **Evidence:** confirmed (Things app on the sandbox, 2026-10-11:
  Upcoming lists "18 Oct ⟳ SEED repeat weekly" and "Waiting ⟳ SEED repeat monthly after
  completion"; capture `testdata/captures/recurrence-completion-2026-10-11.json`: the
  template's `tir` is moved to the next occurrence)
- **Symptom:** Things shows each repeating template in Upcoming, and in the Upcoming
  section of its area or project, as its next occurrence: a date for a fixed schedule,
  "Waiting" for an after-completion series whose current instance is still open.
  `things_list_upcoming` lists neither, because the server hides templates from every
  list (KI-05); before that they were wrongly listed in Someday.
- **Root cause:** templates are hidden on purpose: listed as ordinary to-dos they invite
  writes that break the series (KI-01). The app keeps the next occurrence in the
  template's `tir` (protocol notes §5.3, captures): the weekly seed's template was
  created with `tir` 2026-10-18 and moved to 2026-10-25 when the 18 October occurrence
  was completed early; the after-completion template has `tir: null` while its instance
  is open ("Waiting") and got 2026-11-11 when that instance was completed. A computation
  from `rr` alone gives 18 October after the early completion. The SDK mirror does not
  store `tir` (spike report §4 B4); arthursoares/things-cloud-sdk#41 proposes it.
- **Fix direction (v2.1.0):** list templates in Upcoming only, read-only (`repeating:
  "template"`), dated by the template's `tir`, or as waiting when `tir` is null; needs
  `tir` in the mirror ([arthursoares/things-cloud-sdk#41](https://github.com/arthursoares/things-cloud-sdk/pull/41)).
  Owner decision 2026-10-12: `tir`, not a computation from `rr`. Writes stay refused
  (KI-01).

### KI-13 · Tasks under headings are missing from project listings
- **Follow-up (2026-11-21):** project task pages add `headings`, an ordered UUID/title list including empty and archived headings and excluding direct and inherited trash (including descendants of a trashed project). All existing envelope fields and task pagination semantics remain unchanged; other tools omit this field. Heading metadata shares the 24 KiB budget, can reduce the task count on a byte-limited page, and returns an explicit `item_too_large` error if it cannot fit. No Things Cloud writes change; native heading assignment remains outside this read-only change. Tests: `TestProjectHeadings_KI13_*`.
- **Status:** fixed ([#21](https://github.com/pachamaker/things-cloud-mcp/pull/21), `a53bb30`) · **Evidence:** confirmed on
  the sandbox account: before the fix, e2e run 38139217523 on `main` logged
  `SEED under heading` as missing from its project; with it, a local
  `TestSandboxSeedChecks` run (2026-10-11, run `e2e-20261011-1246-fb3f`) lists it.
  The seed check fails if the to-do goes missing again
- **Root cause:** SDK `State.TasksInProject` filters on `project_uuid`. In
  Things, a task placed under a heading carries the heading in `agr` and usually no
  `pr`; its project is the heading's project.
- **Fix:** `readModel.TasksInProject` (`server/readmodel.go`) lists the to-dos directly
  in the project (SDK `TasksInProject`), then, for each of the project's headings in
  heading order (SDK `HeadingsInProject`), its to-dos (SDK `TasksUnderHeading`); each
  group keeps the SDK's index order. A to-do with both `pr` and `agr` is listed once,
  under its heading. Open-list filtering (KI-05) and `limit`/`offset` apply to the
  merged list. Every task output now carries `heading_id`; `things_list_project_tasks`
  adds `heading_title`. Tests: `TestReadModel_KI13_ProjectIncludesHeadings`,
  `TestReadModel_KI13_ProjectHeadings`, `TestProjectTasksResult_KI13_HeadingFields`;
  the offline harness self-test checks `SEED under heading` against the SDK's SQLite
  mirror.
- **SDK limitations:** `HeadingsInProject` applies the to-do status/trash filters to
  the headings themselves, so the server asks for all headings and lets each to-do's
  own status decide (an archived heading does not hide an open to-do). Whether Things
  also sets `tr` on the to-dos of a trashed heading is not verified; the server treats
  them as trashed with it. One query per heading, on top of the SDK's query per row.
- **Not done:** `project_id` stays the to-do's own `pr`, so it is empty for a to-do
  under a heading (name-resolved project and heading: ADR-0006); `things_list_area_tasks`
  and the view classifier do not resolve projects through headings.

### KI-14 · Output hides what the model needs; IDs instead of names
- **Status:** open (`heading_id` in every task output and `heading_title` in project
  listings since KI-13) · **Evidence:** confirmed (`server/mcp.go:22-100`)
- **Symptom:** the model must make extra calls to turn `project_id`/`area_id`/tag UUIDs
  into names; it cannot see which view a task is in, whether it is in This Evening,
  under which heading, whether it repeats, or how many checklist items it has.
  `project_id` silently means "parent task" for subtasks.
- **Fix direction:** ADR-0006 tool surface v2 (enriched, name-resolved output).

---

## P1 — Consistency and workflow

### KI-06 · No atomic batch, no read-after-write contract
- **Status:** open · **Evidence:** confirmed for this server; the "does not exist" error
  string does not occur anywhere in this repo — it most likely comes from a second,
  Mac-local connector (e.g. `hald/things-mcp`, which writes through the Things URL
  scheme: its `json` bulk command needs Things.app to have synced the target first).
  KI-25 makes it worse: items written by current Things apps never reach this server's
  mirror
- **Symptom:** creating several tasks and then editing them is slow (each write is a
  pre-sync + commit + post-sync, `server/write.go:484-511`) and the operator falls back to
  a local connector whose JSON batch is all-or-nothing and depends on Things.app
  having synced.
- **Root cause:** one-item-per-commit writes; write tools return only a UUID; no batch
  tool with per-item results; two independent writers (cloud MCP and Things.app via
  URL scheme) with different consistency models.
- **Fix direction:** ADR-0006 — `things_batch` that commits N items in one history
  commit (the protocol already supports multi-item commits, see `things-cli batch`),
  validates all preconditions first, and returns per-item results plus the resulting
  entities. Make the remote MCP the only writer.

### KI-12 · Tags are addressed only by UUID; the model invents tags
- **Status:** open · **Evidence:** confirmed (`server/write.go:150-167`)
- **Fix direction:** accept tag *titles*, resolve against existing tags
  (case-insensitive), reject unknown names with a list of close matches. Tag creation
  stays a separate, explicit tool.

### KI-15 · CI never runs
- **Status:** fixed (PR #7, on `main` via PR #8, `fe8c3e2`): `.github/workflows/ci.yml` runs
  `go mod tidy -diff`, `go build -o /dev/null ./...`, `go vet ./...` and
  `go test -race ./...` on every pull request and every push to `main`, with the Go
  version from `go.mod`; `.github/Workflows/` (old `go.yml`, Fly.io deploy, nested
  duplicate) is deleted. `govulncheck` runs since KI-32, `staticcheck` since KI-33
  (phase 0) · **Evidence:** confirmed
- **Root cause:** workflows live in `.github/Workflows/` (capital `W`) — GitHub only
  reads `.github/workflows/`. There is also a nested duplicate
  `.github/Workflows/.github/Workflows/deploy.yml`. `go.yml` pins Go 1.23 while
  `go.mod` requires 1.25 (the SDK's minimum). The previously failing `TestIntegration/query_change_log`
  passes since PR #1.
- **Fix direction:** ADR-0007.

### KI-16 · Hard-coded runtime assumptions from the Fly.io era
- **Status:** fixed — cache at `$DATA_DIR/things-upstream.db` (PR #4); module
  renamed to `github.com/pachamaker/things-cloud-mcp` (SDK migration); the version comes
  from `-ldflags "-X main.version=…"` (Dockerfile `ARG VERSION`, default `dev`) and is
  reported in MCP `serverInfo` and on `/` (phase 0); release image (phase 2): static
  `CGO_ENABLED=0` build with `-trimpath` on `distroless/static-debian13:nonroot`, both
  base images pinned by digest, uid `65532` with `/data` (`0700`) owned by it, image
  `HEALTHCHECK` through `things-server healthcheck` (the public `/` on loopback; no shell
  in the image), and `release.yml` pushing linux/amd64 + linux/arm64 to GHCR on `v*`
  tags after the CI checks · **Evidence:** confirmed
- **Verified (2026-10-11, locally):** both platforms build; the binary is static and
  carries the version; offline (`--network none`) the image exits with the auth or
  credentials error, and with dummy credentials creates the cache in a fresh named
  volume as uid `65532`; two `--no-cache` multi-arch builds with `SOURCE_DATE_EPOCH` and
  `rewrite-timestamp` give identical digests. **Not verified:** the release workflow
  itself (runs on the first tag) and pulling the image on the VPS.
- **Still open elsewhere:** `/readyz` and structured logs (roadmap Phase 2).
- **Fix direction:** ADR-0001 (fork identity) and ADR-0002 (deployment).

### KI-34 · The write path has no automated end-to-end check on a real account
- **Status:** in-progress — harness and workflow on `main` (PR #9); the sandbox account
  and the `things-sandbox` environment exist. First CI run 2026-10-11
  ([run 38093792463](https://github.com/pachamaker/things-cloud-mcp/actions/runs/38093792463)):
  `TestSandboxE2E` passed all 12 subtests against Things Cloud (placement, edit,
  lifecycle, checklist, `repeat` rejection, reads, 409 retry, observer mirror, wire
  check, cleanup of 13 objects); the next two steps, `TestSandboxSeedChecks` and
  `TestSandboxCleanupLeftovers`, failed with `429 Too Many Requests` (KI-27): each starts
  a fresh server with a full initial sync right after the previous one. Runs
  [38139037091](https://github.com/pachamaker/things-cloud-mcp/actions/runs/38139037091)
  and [38139217523](https://github.com/pachamaker/things-cloud-mcp/actions/runs/38139217523)
  (2026-10-11, `main` `d4f20fc`) reached the seed checks and failed only on `SEED tagged`:
  its `tg` held `DB1Y39WquEtbCvrGVFH8qg`, not the one live tag titled `SEED tag`. The
  harness reads `tg` exactly as the SDK does, so this is seed data, not a read bug; the
  seed check now says what the to-do carries (a deleted tag, a tag with another title,
  an unknown UUID) and how to fix it in the app (`docs/testing/sandbox-e2e.md`, "Fixing
  seeds"), and looks seeds up by kind, so a checklist item or area named like a seed no
  longer counts (branch `KI-34-seed-tag-report`). A local run of that branch at
  13:02 UTC the same day passed every seed check: `SEED tagged` carries `SEED tag`, and
  the KI-05 templates are logged as known issues. History had one change more than at
  the failed run, so the seed was most likely corrected in the app in between ·
  **Evidence:** confirmed
- **Symptom:** the only end-to-end checks were the shell scripts in `tests/`. They write
  into whatever account the server uses, cover part of the tools, check nothing on the
  wire, and leave areas and tags behind. A payload regression of the KI-01/KI-26/KI-31
  kind would first show up as broken Things apps.
- **Fix direction (done on the branch):** Go tests behind build tag `e2e`: the server
  in-process on a temp `DATA_DIR`, a real MCP client on `/mcp`, credentials only from
  `THINGS_SANDBOX_*` or `THINGS_SANDBOX_ENV_FILE`, an account guard (area
  `MCP E2E SANDBOX`, username ≠ `THINGS_USERNAME`), a write firewall that refuses any
  commit outside the verified write set or outside the run's own objects before it is
  sent, a deterministic 409 retry test, an independent observer client that checks the
  stored history and its own mirror, run-prefix titles with cleanup (also on failure)
  and a leftover cleanup test, a 1 request/s throttle, and read-only checks of a manual
  seed list (`Task7`, repeating to-dos). Offline self-test against an in-memory fake:
  `go test -tags 'e2e fakecloud' -run '^TestSandbox' ./server`.
- **Manual CI run near UTC midnight (2026-11-09):** [run 42538304998](https://github.com/pachamaker/things-cloud-mcp/actions/runs/42538304998/job/128907425240#step:4:24)
  on `ac3a284` reached the offline self-test at 00:06 UTC, inside the harness's
  15-minute midnight guard. `THINGS_E2E_REQUIRE_RUN=1` converted the four guarded
  skips into failures. The real sandbox, seed checks, and cleanup steps were skipped,
  so the run provides no end-to-end result against Things Cloud. The standard CI
  [passed on `ac3a284`](https://github.com/pachamaker/things-cloud-mcp/actions/runs/42538112302)
  and [on `8d25067`](https://github.com/pachamaker/things-cloud-mcp/actions/runs/42538415081),
  which changed only documentation. For manual verification, run `Sandbox e2e` well
  outside 23:45–00:15 UTC. The scheduled start at 03:17 UTC leaves that margin.
- **Remaining:** a green seed-check run in CI (green locally on 2026-10-11), then a Mac +
  iOS round trip (ADR-0004). Since
  phase 0 the harness retries a GET after a 429 (30 s, 1 min, 2 min, or `Retry-After`;
  commits are never retried) and the workflow gives the seed and cleanup steps room for
  it; not yet confirmed against Things Cloud. The second CI run (2026-10-10, 23:44 UTC)
  was green but skipped every test inside the midnight window; since then CI sets
  `THINGS_E2E_REQUIRE_RUN=1`, which turns a skip into a failure. The midnight window and
  the wire check's day follow `THINGS_TIMEZONE` (branch `KI-34-harness-owner-timezone`);
  the workflow does not set it, so CI runs on the UTC day. `things_edit_task` with `when: "none"`
  writes `sr`/`tir` without `st`, which is not a verified placement: the firewall refuses
  it, so the harness does not exercise it; capture what the official client sends, or
  write `st` explicitly.

### KI-17 · Global mutable state in the server package
- **Status:** open · **Evidence:** confirmed (`server/main.go:20-24`, `server/write.go:21`)
- **Impact:** handlers cannot be tested in isolation; two `History` objects (the
  syncer's and the writer's) keep separate cursors.
- **Fix direction:** introduce an `Engine` struct owning client, syncer, writer, clock
  and config (ADR-0006, target architecture in `docs/architecture.md`).

---

## P2 — Quality

| ID | Issue | Where |
|---|---|---|
| KI-18 | N+1 queries: every list loads each task + tags separately; since the SDK migration every view loads all open to-dos | SDK `sync/state.go` (`scanTaskUUIDs`), `server/readmodel.go` |
| KI-19 | `things_search_tasks` has no limit and scans all tasks in Go. Bounded reads implemented under [ADR-0008](adr/0008-bounded-mcp-reads.md), pending the next major release. [Verification and migration](testing/bounded-mcp-reads.md). | `server/mcp.go:666` |
| KI-20 | Change detection calls `time.Now()` directly (non-deterministic tests) | SDK `sync/detect.go`; not used by the server |
| KI-21 | Retry classification by substring of the error text — fixed for syncs by the SDK (typed `*HTTPError`); write 409 detection is a suffix match until the SDK types `History.Write` errors (spike report §4 B2) | `server/write.go` `isConflictError` |
| KI-22 | `Host` header set manually and misleadingly | SDK `client.go:117` |
| KI-23 | 14 CLI tools without tests; several duplicated server write logic with a divergent wire format — resolved: removed with the SDK migration (upstream has its own `things-cli`) | — |
| KI-24 | Write tools have no MCP annotations beyond defaults (`destructiveHint` defaults to true, so every write asks for confirmation; no `idempotentHint`) | `server/mcp.go:1095-1329` |
| KI-33 | ~~`staticcheck` (2026.2.1) fails with U1000: `authHandlerMiddleware` is never used~~ — fixed (phase 0): the dead middleware is deleted (`/mcp` auth stays with KI-07/ADR-0002) and `staticcheck -tags 'e2e fakecloud'` runs in CI | `.github/workflows/ci.yml` |

## P1 — Resilience against Things Cloud behaviour (reported by other implementations)

| ID | Issue | Evidence | Fix direction |
|---|---|---|---|
| KI-27 | `429 AbusePrevention` on reads: every tool call syncs, bursts of calls trip it | [wbopan#32](https://github.com/wbopan/things-cloud-mcp/issues/32) | Coalesce/throttle syncs (freshness window), backoff on 429 — done for syncs in `server/syncgate.go` (PR #4); writes are not gated. The sandbox harness retries GETs after a 429 (phase 0): consecutive CI steps hit it on the first run (KI-34) |
| KI-28 | ~~History key change or `404 AccountIssue` after an account reset leaves a stale cursor~~ — fixed: the server checks the account's history and rebuilds the mirror (details below) | [wbopan#27](https://github.com/wbopan/things-cloud-mcp/issues/27), [#35](https://github.com/wbopan/things-cloud-mcp/issues/35) | Done in `server/mirror.go`, `server/syncgate.go` |
| KI-29 | ~~One malformed historical tombstone can block processing~~ — fixed: tombstones need only `dloid`, target-less ones are skipped and logged (details below) | [arthursoares#37](https://github.com/arthursoares/things-cloud-sdk/issues/37) | Done ([#32](https://github.com/pachamaker/things-cloud-mcp/pull/32)): SDK fork commit `4d63f48` ([arthursoares#42](https://github.com/arthursoares/things-cloud-sdk/pull/42)), log in `server/syncgate.go` |
| KI-30 | Client identity is a Things 3.22-era build (`ThingsMac/32209501`; 3.23 is `32300536`) | SDK `client.go` (`DefaultClientInfo`, `ThingsUserAgent`) | Hypothesis: the cloud may adapt responses to the client version. Decide deliberately (see `legal-and-risk.md`); do not change blindly |
| KI-31 | Negative `ix` crashed Things on Mac and iOS at launch in another implementation | [wbopan#16](https://github.com/wbopan/things-cloud-mcp/issues/16) | Never write negative indexes; verify what the official client sends for new items. The official client itself writes negative `ix` and `ti` (`-867`, `-2383`; `testdata/captures/recurrence-seeds-2026-10-11.json`), so the sign alone does not explain the crash; the rule stays until a capture does |
| KI-37 | `History.Items` decodes a whole page at once: one history slot whose envelope has a wrong-typed `t` or `e` fails the page, and every later sync fails on it | SDK `items.go` (`json.Unmarshal` into `[]map[string]Item`); found with KI-29, not observed in an account | SDK: decode slot by slot; skip only envelopes that cannot carry entity data, record them (`ItemSkipped`), keep failing on the rest |
| KI-38 | The SDK sync engine does not apply legacy `Tombstone` items (they become `UnknownChange`) and does not map legacy identifiers, unlike its `state/memory` store, so deletions from pre-migration histories may stay visible in the mirror | SDK `sync/process.go` `processItem`, `state/memory/memory.go` | SDK: handle `Tombstone` and legacy identifiers in `sync` as `state/memory` does; check an old account's history first |

### KI-28 · A reset account leaves the mirror on a dead history
- **Status:** fixed ([#30](https://github.com/pachamaker/things-cloud-mcp/pull/30), `server/mirror.go`, `server/syncgate.go`) · **Evidence:**
  confirmed in SDK v0.6.0 code; the reports come from another implementation
  ([wbopan#27](https://github.com/wbopan/things-cloud-mcp/issues/27),
  [#35](https://github.com/wbopan/things-cloud-mcp/issues/35)); not reproduced on a real
  reset account
- **Symptom:** after the owner resets Things Cloud (or re-creates the account from a Mac),
  every read fails with `404 AccountIssue` at an old index, or, if the old history stays
  readable, the server keeps serving the old tasks with no error. Writes go to whatever key
  the writer took at startup.
- **Root cause (SDK v0.6.0):** once `sync_state` holds a history key, `Syncer.Sync` uses it
  forever and never asks the account again (`sync/sync.go:94-99`); its "history changed,
  start fresh" branch can never run (`sync.go:118-121`); a stored cursor at or beyond the
  history head returns no changes silently (`sync.go:132-134`). A 404 surfaces as
  `*things.HTTPError` without the `things-response: AccountIssue` header.
- **Fix:** the mirror belongs to one history. A history check verifies the account (its
  current history key) and reads that history's head, then compares both with the key and
  cursor the SDK stored in `sync_state` (the SDK has no getter; the server reads the row
  through a separate read-only connection, as the SDK's replay backup does). The mirror is
  stale when the key changed or the stored cursor is ahead of the head. Checks run at
  startup, on reads every 15 min, after a 404 on the mirrored history (at most once a
  minute) and before a write when the last check is older than a minute, so a write never
  lands in a history a reset left behind. A failed check never fails a good read.
- **Rebuild:** the sync gate starts it in the background; meanwhile every tool
  call gets `the local Things mirror is being rebuilt …; try again in a minute`. The mirror
  file (with `-wal`/`-shm`) moves to `things-upstream.db.before-rebuild` next to it,
  replacing the previous copy; a fresh mirror is synced from index 0, and the writer moves to
  the new key. A failed rebuild leaves the error (redacted, KI-35) with the time of the next
  attempt; the retry resumes the half-built mirror instead of replacing the backup. Rebuilds
  back off from 1 min, doubling to 1 h, and the backoff resets once a check finds the mirror
  on the account's history, so a mirror that stays stale cannot loop on full resyncs. At
  startup the same runs before the server listens.
- **Tests:** `server/syncgate_history_test.go` (gate: check intervals, rebuild in the
  background, backoff, no loop) and `server/mirror_test.go` (an `httptest` Things Cloud with
  real SDK mirrors: key change at startup and while running, a frozen old history, a cursor
  ahead of the head, a write after a reset, a failed and resumed rebuild, no history key, no
  key in tool errors or the log).
- **Not verified:** a real account reset (sandbox account: reset it, then run the server on
  the old `DATA_DIR`); whether Things Cloud deletes the old history or keeps it readable.

### KI-29 · One malformed history item stops every sync
- **Status:** fixed for tombstones ([#32](https://github.com/pachamaker/things-cloud-mcp/pull/32)): the server builds against the SDK fork commit
  [`4d63f48`](https://github.com/pachamaker/things-cloud-sdk/commit/4d63f48f49dc598c606ba3df60db16df182157a0)
  (branch `fork-integration`, ADR-0001), which carries the fork branch
  [`fix/tombstone-read-target`](https://github.com/pachamaker/things-cloud-sdk/tree/fix/tombstone-read-target)
  (`f3c99ad`, proposed upstream as
  [arthursoares#42](https://github.com/arthursoares/things-cloud-sdk/pull/42)), and logs
  every item the SDK skips. Other malformed items stay fail-closed (below); whole-page
  decode is KI-37 · **Evidence:** confirmed in code, SDK tests and
  `server/syncgate_skipped_test.go`; the reported tombstone shapes come from
  [arthursoares#37](https://github.com/arthursoares/things-cloud-sdk/issues/37)
- **Where a malformed item stops the sync (SDK v0.6.0):**
  1. `items.go` `History.Items` decodes the whole page: a wrong-typed `t` or `e` fails it (KI-37).
  2. `sync/process.go` `ValidateTaskReadKinds`: an unknown `Task*` kind fails the batch —
     intended, it must stay loud (KI-25).
  3. `sync/process.go` `processItems`: any `processItem` error rolls back the batch together
     with its cursor, so every later sync fails on the same item and all tools fail with
     `pre-read sync failed: processing item at server index N: …`. Item errors: task payload
     that is not an object or has wrong types, a note delta that does not apply (fails closed
     since arthursoares#35), wrong types in area, tag or checklist payloads, and any
     `Tombstone2` whose payload does not decode as a whole — including a non-numeric `dld`,
     a field the mirror never stores. An empty-object tombstone (the actual item in #37)
     decodes and does not block reads.
- **Why the server cannot quarantine:** the SDK saves the cursor in the batch's own
  transaction; the server sees only the error. Advancing the cursor from outside would drop
  every other item of that page.
- **Fix (SDK):** `processTombstone` decodes only `dloid` and applies the deletion whatever
  `dld` holds. A tombstone with no usable target (not an object; `dloid` missing, null,
  empty or not a string) deletes nothing, so it is skipped as the new `ItemSkipped` change:
  logged in `change_log`, returned by `Sync`, cursor advanced. Task, area, tag and checklist
  payloads that do not decode still stop the sync, so no entity data is skipped.
- **Fix (server):** `go.mod` replaces the SDK with the combined fork commit.
  `logSkippedItems` (`server/syncgate.go`) logs every `sync.ItemSkipped` the SDK returns,
  from the startup sync and from every gated sync, as
  `[SYNC] skipped history item <index> (<kind> <item UUID>): <reason>`: no payload, no
  history key (KI-35).
- **Tests:** `TestMirror_KI29_SkippedTombstoneIsLoggedAndTheSyncGoesOn`
  (`server/syncgate_skipped_test.go`): an `httptest` Things Cloud whose history holds a
  `Tombstone2` with a non-numeric `dld` and one without `dloid`, present at startup or
  arriving while the server runs. The sync succeeds, the deletion applies, and the log
  shows exactly one skip, without payload or history key. On SDK v0.6.0 both cases fail
  with `processing item at server index 2: unmarshaling tombstone payload`.
- **Remaining:** drop the `replace` once an upstream release carries arthursoares#42.
  KI-37 (page decode) and KI-38 (legacy `Tombstone`) stay open. The task-item cases stay
  fail-closed by design; the error already names the history index.
- **Writes:** the server writes `Task6`, which skips the SDK's Task7 write preflight, so the
  write half of arthursoares#37 does not affect it.

### KI-45 · MCP cannot create or move a to-do under a heading
- **Status:** production refuses assignment on create and edit. The test-only encoder
  still requires native protocol evidence and sandbox/client verification.
- **Request (2026-11-21):** add `heading` to create/edit; preserve dates, tags and
  notes on moves; do not touch the owner's account.
- **Cause:** the MCP schema, request structs and handlers omit `heading`; `project`
  deliberately rejects heading UUIDs (KI-10). Creation always used `agr: []`.
- **Contract:** `heading` infers the project; an explicit project must match;
  reject parent_task/area conflicts, missing/trashed/non-open destinations and
  repeating targets or destination containers. Heading-only edits write membership
  and modification time, never scheduling, tags, notes or indexes. Existing
  project moves still clear the heading. No `heading: "none"` in this change.
- **Reference:** pinned SDK CLI `taskUpdate.Heading` and create `--heading` write
  `agr`. The proposed MCP payload explicitly sets the owning `pr` and clears `ar`
  to avoid conflicting old containers; this combination still needs a native
  capture under protocol §8. Do not mark `agr` verified from mocked tests.
- **Checks:** `server/write_heading_test.go`: create, same/cross-project move,
  field preservation, explicit edits, invalid destinations, recurrence refusal,
  MCP forwarding and schema. Tests intercept HTTP commits in process; no accounts.
- **PR validation (2026-11-21):** unit/race tests, build, vet, tidy, staticcheck,
  govulncheck, actionlint, full fakecloud harness and opt-in heading fakecloud suite
  passed locally. No live Actions dispatch or account writes performed.
- **Read-only sandbox capture (2026-12-01):**
  [workflow run 46675102635](https://github.com/pachamaker/things-cloud-mcp/actions/runs/46675102635)
  exported three Task7 creates and made zero commits. The task created under a
  heading has `agr: [headingUUID]`, `pr: []`, `ar: []` and `ix: 0`. The heading
  carries the project's ID in `pr`. The capture contains no modify operations,
  and the current evidence check rejected it. The exact client version is
  unknown. Read-back now resolves `project_id` through the heading for this
  native placement shape.
- **Release gate:** native sandbox capture of creation/assignment and moves,
  fixture comparison, sandbox e2e wire rules/scenarios, Mac+iOS sync and restart.

### Project triage over MCP (KI-06, KI-13, KI-14, KI-45)

- Read task detail for explicit trash membership, scheduling state, recurrence
  role and the container index. A task may remain open while in Trash.
- The existing trash command now rejects nonempty headings. For empty headings
  it submits against the mirror cursor used for validation and returns a conflict
  if that cursor is stale. It checks trash state after a successful commit.
- Native sandbox evidence for heading assignment, project ordering and
  transfers before deleting a heading remains necessary. The current protocol
  evidence does not establish how to reproduce these operations on native
  Task7 objects with the supported Task6 writer.

- Guarded requests pin the ancestor and reconcile the original history slot
  after a timeout, including after process restart. A confirmed request is
  never written again. The ledger records a mirror reset and checks the
  predecessor slot before replay, including when a history keeps its key.
  Reusing a request ID with changed arguments is rejected.
- The four tool names are registered when writes are enabled. Empty-heading
  deletion and guarded root project moves use verified write fields. Candidate
  reorder, rename, heading transfer and guarded heading-create encoders run
  only under fake-cloud tests. A captured native create includes `rr: null`.
  Guarded creation uses a separate ledger format without `rr` and still needs verified
  evidence for that shape. No native capture establishes the other candidate
  write shapes.

### Move an existing project between Areas (ADR-0004, KI-10)

- **Native evidence:** the 2026-12-02 sandbox capture at slot 3410 contains one
  Task7 modification on the original project UUID. The only fields are `ar`
  (destination Area), `ix` (signed position), and `md` (modification time). The
  preceding observation of two project modifications occupied slot 3408.
  [Sanitized fixture](../testdata/captures/project-area-move-2026-12-02.json).
- **Implementation:** `things_move_project(project_uuid, area_uuid)` moves the
  project ahead of existing active items in the target Area. An already
  assigned project retains its position. The SDK write uses the same history
  index as the mirror checks. The command keeps its project UUID and sends no
  descendant modifications.
- **Verification:** the run-owned sandbox test confirmed a single project
  modification, stable UUID, read-back after sync, unchanged heading, tasks
  and checklist, and zero writes for an invalid request or same-Area replay.
  Offline tests cover the stale-ancestor conflict before POST. The live sandbox
  run on 2026-12-02 moved an existing project with a weekly template and one
  linked instance. The project kept its UUID, and both recurrence objects
  stayed identical after sync. History slot 3426 changed just the project.
  [Sandbox run](https://github.com/pachamaker/things-cloud-mcp/actions/runs/46954566948).
  See the [capture procedure](testing/sandbox-e2e.md#capturing-a-project-move-between-areas).
