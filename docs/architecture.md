# Architecture

Reference for maintainers and operators. The current state describes `v4.5.0`
(`0c14869`), verified on 2026-12-05. Section 7 records the target design.
See the [architecture decisions](adr/README.md).

## 1. Goal and constraints

**Goal.** One person manages their Things 3 tasks from any device (iPhone, iPad, Mac,
web) through Claude or ChatGPT, from anywhere, without a Mac being online.

**Hard constraints**

| Constraint | Consequence |
|---|---|
| Things has no public API; only the private Things Cloud sync protocol | We speak that protocol directly and own every byte we write (see [`protocol/things-cloud.md`](protocol/things-cloud.md)) |
| The private protocol can accept writes that the official apps cannot handle | MCP checks the requested change and SDK preflight also constrains supported Task7 writes |
| Claude/ChatGPT call remote MCP servers from their own cloud, not from the phone | The server must be reachable over public HTTPS and must authenticate callers (OAuth) |
| Single user, single Things account | No multi-tenancy; SQLite is enough; one process |
| Repetition, Today "confirmation" and similar logic run inside the Things apps | The server sees their results only after an app syncs; some views must be derived |

**Quality attributes, in priority order:** data safety → correctness of views →
security → operability → latency → breadth of features.

### What the owner can do through MCP

| Scenario | Available operations |
|---|---|
| Review and plan | Read Inbox, Today, Anytime, Upcoming, Someday and completed tasks. Search titles and notes or inspect a task, its checklist, a project, an Area or tags. |
| Capture and triage | Create a to-do with notes, start date, deadline and existing tags. Put it in a project or heading, reschedule it, move it to an Area, or send it to Inbox. |
| Organise a project | Create projects, Areas, tags, headings and checklist items. Move an open project to an existing Area while preserving its UUID and contents. |
| Close or recover a to-do | Complete, cancel, reopen, trash or restore an eligible to-do. Cancellation is a separate status, and a repeated cancellation sends no second commit. |

The API is [documented by tool](mcp-tools.md). The server exposes both personal
read-only workflows and owner-authorised writes. Scheduling a task sets its start
date or deadline. Recurrence, automatic reminders and project completion or
cancellation remain operations in Things. Some registered guarded heading or
ordering actions return a protocol-evidence error for unsupported writes.

## 2. System context

```mermaid
flowchart LR
  user([Owner<br/>iPhone · iPad · Mac · Web])
  subgraph AI["AI assistants (vendor cloud)"]
    claude[Claude<br/>custom connector]
    chatgpt[ChatGPT<br/>connector / app]
  end
  subgraph VPS["Owner's VPS"]
    mcp[things-cloud-mcp]
  end
  cloud[(Things Cloud<br/>cloud.culturedcode.com)]
  apps[Things apps<br/>Mac · iOS · iPadOS · watchOS]

  user -- chat --> claude
  user -- chat --> chatgpt
  claude -- "MCP over HTTPS + OAuth" --> mcp
  chatgpt -- "MCP over HTTPS + OAuth" --> mcp
  mcp -- "history pull / commit" --> cloud
  apps -- "history pull / commit" --> cloud
  user -- uses --> apps
```

The server is just another sync client of Things Cloud, next to the official apps.

## 3. Runtime and deployment

```mermaid
flowchart TB
  subgraph Host["VPS"]
    proxy[Reverse proxy<br/>public HTTPS]
    idp[Pocket ID<br/>OAuth issuer · passkeys]
    subgraph App["things-cloud-mcp (single Go process)"]
      transport[HTTP<br/>/mcp · OAuth metadata · health]
      engine[Server<br/>queries · commands · owner clock]
      syncer[Sync engine<br/>history → SQLite]
      writer[History writer<br/>validated commits]
    end
    db[(SQLite WAL<br/>$DATA_DIR/things-upstream.db)]
  end
  cloud[(Things Cloud)]

  proxy --> transport --> engine
  proxy --> idp
  transport -. "validate JWT (JWKS)" .-> idp
  engine --> syncer --> db
  engine --> writer
  syncer --> cloud
  writer --> cloud
```

The owner deployment was running a digest-pinned `v4.5.0` container in Docker
Compose on 2026-12-05. The container was healthy with zero restarts. Nginx
routes the public MCP hostname to the loopback-bound service. Pocket ID runs
in a separate container. Writes are enabled and date calculations use
`Europe/Moscow`. The [reference VPS setup](deployment/vps.md) uses Caddy.

`GET /` reports HTTP availability and server version. The HTTPS `/mcp` route
checks the OAuth token's issuer, audience, allowed subject and scopes. A
`things.read` token can read. A `things.write` scope together with server-side
`ENABLE_WRITES=true` enables writes. Successful authorisation still leaves
tool-specific validity and safety checks in place. The client's displayed
tool list may need an explicit metadata refresh after a server upgrade.

At verification, the deployment advertised both scopes in its OAuth metadata.
Unauthenticated `/mcp` returned `401` and the former REST health path returned
`404`. This check covered the server's discovery and authentication responses.

## 4. Code map (current)

This module (`github.com/pachamaker/things-cloud-mcp`) contains only the server. The
protocol client and the sync engine are the
[`arthursoares/things-cloud-sdk`](https://github.com/arthursoares/things-cloud-sdk)
dependency. The `v4.5.0` [module pin](../go.mod) resolves it to the fork's
`fork-integration` commit `4b9b52e`. The fork retains recurrence and placement
fields, handles tombstones without a target and supports fixed-ancestor Task7
writes and sparse to-do cancellation (ADR-0001). Differences from the embedded
copy this repo used to carry: `docs/2026-10-10-upstream-sdk-spike.md` §3–§4.

| Path | Role | Notes |
|---|---|---|
| `server/main.go` | Process wiring, MCP router, graceful shutdown | Globals `client`, `mirrorDB`, `mirror`, `history`; cache at `$DATA_DIR/things-upstream.db` |
| `server/mirror.go` | Owns the mirror file and its Syncer; history check (account key + head vs the stored key + cursor) and rebuild | KI-28; one backup `things-upstream.db.before-rebuild` |
| `server/auth.go` | OAuth resource server: config, JWKS cache, RFC 9068 token checks, RFC 9728 metadata, per-tool scopes | Every data route goes through a `gate` (KI-07) |
| `server/mcp.go` | MCP tool registry and read handlers, output formatting | `mark3labs/mcp-go` v0.44, Streamable HTTP, stateless |
| `server/write.go`, `server/preconditions.go` | Common write commands, wire payload builders, ID generator and validation | `historyMu` serialises writes. Preconditions use a synced mirror and reject recurrence writes. |
| `server/task_cancel.go`, `server/project_area_move.go`, `server/project_triage*.go` | Cancellation, project Area moves and guarded project organisation | Checked-ancestor writes and read-back where supported. Guarded operations require version and request IDs. |
| `server/sql_page.go` | SQLite collection pages, inherited Trash, catalog projections and Unicode search | Uses read-only access to the pinned SDK schema under the sync gate (ADR-0008) |
| `server/readmodel.go` | SDK detail reads and reference behavior for lists | The parity suite compares SQL selection with this model |
| `server/views.go` | View classifier (Inbox/Today/Anytime/Someday/Upcoming, This Evening) over `State.AllTasks` | Compares civil dates against the owner's day; reads `dds` and `sb`, not `tir` (KI-02) |
| `server/today.go` | `THINGS_TIMEZONE` parsing, `ownerToday()` | Global `ownerZone`, set once in `main` |
| `domain/civil` | Civil date, clock, owner's "today", wire encoding of day values, zone loading (ADR-0003) | Pure; embeds `time/tzdata` |
| `server/syncgate.go` | Serialises and coalesces `Syncer.Sync()`, backs off on 429, runs history checks and background rebuilds with backoff, logs the history items the SDK skips | The SDK `Syncer` has no lock (KI-27, KI-28); skipped items: KI-29 |
| `server/redact.go` | Hides the URL of a failed Things Cloud request where SDK errors enter the server (sync gate, `historyWrite`, startup) | The URL carries the history key, a bearer capability (KI-35) |
| SDK `thingscloud` | HTTP client, histories, items, wire types (`Task6`/`Task7`), Base58 codec, notes, account | `History.Write` refuses non-canonical IDs |
| SDK `sync` | `Syncer`: incremental pull, per-batch cursor, cache replay with backup, SQLite store, `State` queries | The fork stores `rr`, `rt`, `sb`, `dds` and `tir`, and skips tombstones without a target as `ItemSkipped`. |
| `tests/*.sh` | Black-box scripts against a deployed server | Hit a real account; must target a sandbox |

## 5. Runtime flows (current)

### 5.1 Read

```mermaid
sequenceDiagram
  participant A as Assistant
  participant M as MCP handler
  participant G as Sync gate
  participant S as SDK Syncer
  participant C as Things Cloud
  participant D as SQLite
  A->>M: tools/call things_list_today
  M->>G: Sync()
  alt no sync in the last 2 s and no 429 backoff
    G->>S: Sync()
    S->>C: GET /history/{id} (head index)
    alt new slots
      S->>C: GET /history/{id}/items?start-index=N (paged)
      S->>D: apply each batch and its cursor (one transaction per batch)
    end
  end
  M->>D: Count visible matches and select ordered page IDs
  D-->>M: Total and selected IDs
  M->>D: SDK details for selected tasks
  D-->>M: Page rows and tags
  M->>M: Release gate and fit summaries to response budget
  M-->>A: JSON text
```

Nearby reads share the sync gate. A recent successful sync can be reused for
up to two seconds. New history may require multiple requests. A sync failure
surfaces as a tool error. Collection responses are revision-bound and paged.
They omit notes by default and cap the compact JSON response at 24 KiB.

The gate also keeps the mirror on the account's current history (KI-28): every 15 min on
reads, after a 404 on the mirrored history and before writes (at most a minute old) it
verifies the account's history key, reads that history's head and compares both with the
key and cursor stored in the mirror. A stale mirror is set aside as
`things-upstream.db.before-rebuild` and rebuilt from index 0 in the background; calls fail
fast with a "being rebuilt" error until it is done, and rebuilds back off up to an hour.

### 5.2 Write

```mermaid
sequenceDiagram
  participant A as Assistant
  participant W as write.go
  participant H as History (writer)
  participant C as Things Cloud
  participant S as Syncer
  A->>W: tools/call things_cancel_task
  W->>S: Sync before write
  W->>W: Validate the target in SQLite
  alt Already canceled
    W-->>A: canceled
  else Open and eligible
    W->>H: WriteAtAncestor using checked cursor
    H->>C: Task7 preflight and sparse commit
    alt Accepted
      W->>S: Sync and verify canceled
      W-->>A: canceled
    else Conflict
      W-->>A: Reread before retrying
    end
  end
```

Write semantics depend on the command. Ordinary `historyWrite` commands commit at the checked cursor,
refuse stale writes without retrying and refresh the mirror on a best-effort basis.
Guarded operations such as cancellation and project Area moves bind the commit
to the checked history cursor, report conflicts and verify the resulting
state. The Things Cloud history is authoritative. SQLite is a rebuildable mirror.

## 6. Domain model

```mermaid
erDiagram
  AREA ||--o{ PROJECT : contains
  AREA ||--o{ TODO : contains
  PROJECT ||--o{ HEADING : groups
  PROJECT ||--o{ TODO : contains
  HEADING ||--o{ TODO : groups
  TODO ||--o{ CHECKLIST_ITEM : has
  TODO ||--o{ TODO : "subtask (pr = parent task)"
  TAG ||--o{ TAG : "parent (pn)"
  TODO }o--o{ TAG : tagged
  PROJECT }o--o{ TAG : tagged
  AREA }o--o{ TAG : tagged
  REPEAT_TEMPLATE ||--o{ TODO : "generates instances (rt)"
```

Ubiquitous language (use these words in code, tools and docs):

| Term | Meaning | Wire |
|---|---|---|
| To-do / task | Actionable item | `Task6`/`Task7`, `tp=0` |
| Project | Container of to-dos with an outcome | `Task6`/`Task7`, `tp=1` |
| Heading | Section inside a project | `Task6`/`Task7`, `tp=2` |
| Area | Long-lived responsibility containing projects and to-dos | `Area3` |
| Start state | Inbox / started / deferred | `st` |
| When / start date | Day the item becomes active | `sr` (+`tir` for Today) |
| This Evening | Sub-section of Today | `sb=1` |
| Deadline | Hard due date | `dd` |
| Things Logbook | Completed or canceled items. The MCP completed view returns completed to-dos, and `things_get_task` can still read a known canceled to-do. | `ss∈{2,3}` |
| Repeating template / instance | Hidden rule-bearing item / generated copy | `rr` / `rt` |
| Civil date | A calendar date in the owner's timezone, no time | encoded as midnight UTC |

## 7. Target architecture (design)

The diagram below records the proposed package split. The running service
still has handlers, use cases and infrastructure wiring in `server/`.

```mermaid
flowchart TB
  subgraph transport["transport/ (thin)"]
    mcpT[mcp: tool schemas, annotations, structured output]
    oauth[auth: RFC 9728 resource metadata + JWT validation]
  end
  subgraph app["app/ (use cases)"]
    q[Queries: views, search, get]
    c[Commands: create, update, move, complete, batch]
    pre[Preconditions: exists · type · not template · not trashed]
  end
  subgraph domain["domain/ (pure, no I/O)"]
    model[Model: Task, Project, Heading, Area, Tag, Checklist]
    view[ViewClassifier]
    civil[CivilDate + Clock + TZ]
    wire[Wire encoders: verified mutations only]
  end
  subgraph infra["infra/"]
    cloudc[Things Cloud client]
    store[SQLite mirror]
    auditl[Audit log]
  end
  transport --> app --> domain
  app --> infra
  infra --> domain
```

Principles:

1. **One `Engine` value** owns config, clock, cloud client, syncer, writer and audit
   log. No package-level mutable state. Handlers receive it explicitly.
2. **Domain is pure.** View classification, date maths and wire encoding are pure
   functions of (entity, today, timezone) and are table-tested.
3. **Commands are validated against the mirror before sending a commit**
   (ADR-0004), committed as one history commit (single or batch), audited, then
   read back and returned.
4. **Wire encoders are an allowlist.** A mutation that is not backed by a capture
   fixture does not have an encoder and therefore cannot be sent.
5. **Reads are freshness-bounded.** Sync on read, but coalesce concurrent syncs and
   skip if the last successful sync is younger than a small window (e.g. 2 s), so a
   burst of tool calls costs one round trip.
6. **Transport is replaceable.** Upgrading `mcp-go` or switching to the official Go
   SDK touches only `transport/`.

See the [roadmap](roadmap.md) for milestones and exit criteria.

## 8. Cross-cutting concerns

| Concern | Current | Target |
|---|---|---|
| AuthN to the server | OAuth bearer tokens on `/mcp`. Local-only mode binds to loopback. Former REST routes return 404. | Continue verifying compatible remote clients and proxy setups (ADR-0002). |
| Secrets | Deployment configuration supplies credentials. SDK request debugging stays off and history URLs are redacted. | Preserve tested secret handling. |
| Time | owner's IANA timezone (`THINGS_TIMEZONE`, UTC if unset) through `domain/civil`; pure date logic takes `today` | injectable clock end to end (ADR-0003) |
| Observability | Process logs and a versioned health endpoint. Guarded triage records request outcomes. | Structured logs and a general write audit log (ADR-0004). |
| Recovery | Mirror sync/rebuild with a pre-rebuild copy. The owner deployment keeps a Compose rollback copy for the previous image. | Use the [deployment runbook](deployment/vps.md) for upgrades, cache recovery and rollback. |
| Testing | Unit and race tests, native wire captures, conformance snapshots and separate sandbox workflows. | Expand native-client coverage for verified protocol changes (ADR-0005, ADR-0007). |
