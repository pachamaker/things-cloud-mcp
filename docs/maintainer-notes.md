# Maintainer notes

### Architecture

```mermaid
flowchart LR
    Assistant["MCP client"]
    Browser["Owner's browser"]
    Things["Things app"]
    Cloud["Things Cloud"]

    subgraph VPS["VPS · Docker Compose"]
        Caddy["Caddy · HTTPS"]
        MCP["Things Cloud MCP"]
        Identity["Pocket ID · OAuth and passkeys"]
        Mirror[("SQLite task mirror")]
    end

    Assistant -->|"HTTPS · MCP with OAuth token"| Caddy
    Assistant -->|"OAuth discovery and token exchange"| Caddy
    Browser -->|"Passkey sign-in"| Caddy
    Caddy -->|"mcp.example.com"| MCP
    Caddy -->|"auth.example.com"| Identity
    MCP -.->|"Fetch OAuth metadata and public keys via HTTPS"| Caddy
    MCP <-->|"Sync and optional writes"| Cloud
    MCP <-->|"Read and update mirror"| Mirror
    Things <-->|"Native sync"| Cloud
```

DNS points both hostnames to the VPS. Caddy routes HTTPS traffic by hostname.
Only Caddy publishes ports in this setup. See the [VPS deployment guide](deployment/vps.md).

## Operational Notes

- **Startup is fail-fast.** The server now requires the initial sync to succeed before it starts serving MCP traffic.
- **Shutdown is graceful.** `SIGINT` and `SIGTERM` trigger an HTTP shutdown with a timeout instead of dropping in-flight requests immediately.
- **MCP lists support pagination.** List tools accept optional `limit` and `offset` values.
- **Old `tir`/`sr` cache corruption is repaired automatically.** Opening a pre-fix sync database triggers a one-time local cache reset and full resync from Things Cloud history.
- **Soft-deleted rows are purged from the local cache after sync.** This keeps the SQLite mirror from growing forever while preserving normal sync semantics.

## Testing

Unit tests need no network: `go test -race ./...`.

End-to-end tests run the real server against a **dedicated sandbox Things account** and
call every MCP tool through `/mcp`. They are opt-in (build tag `e2e`), refuse to write
unless the account has an area titled `MCP E2E SANDBOX`, and inspect every commit before
it leaves the process. Setup, the one-time seed list and the recommended cadence (at most
daily) are in [docs/testing/sandbox-e2e.md](testing/sandbox-e2e.md):

```bash
THINGS_SANDBOX_ENV_FILE=~/.config/things-cloud-mcp/sandbox.env go test -tags e2e -run '^TestSandboxE2E$' -count=1 -v -timeout 30m ./server
```

The older shell suites call a running server (started with `ENABLE_WRITES=true` and
`INSECURE_NO_AUTH_LOCAL_ONLY=true`) and create items in the account it is connected to —
sandbox only. The writing suites stop
before their first write unless the account has the area `MCP E2E SANDBOX`:

```bash
./tests/test-smoke.sh          # Core read/write workflow (11 checks)
./tests/test-mcp.sh 010        # All MCP write tools (44 checks)
./tests/test-mcp-read.sh       # All MCP read tools (29 checks)
./tests/test-mcp-protocol.sh   # JSON-RPC handshake and error handling (11 checks)
```

### macOS Things app test matrix

The broader Things app test matrix tracks **154 cases**. Recorded results are
**126 passed, 2 failed, 8 partial, 1 blocked, and 17 not run**. A partial result
means only part of the expected behavior was verified. ✅ marks a passed case.
The matrix preserves historical app and sync observations. The current test scope
is server behavior exposed through MCP. Earlier test runs also covered the former REST API.
Things Cloud synchronization between Things clients is out of scope.

<details>
<summary>All 154 Things app test cases and recorded results</summary>

| ID | Area | Scenario | Result |
| --- | --- | --- | --- |
| DOC-001 | structure | Organize ongoing work | ✅ |
| DOC-002 | structure | Project handles multiple steps | ✅ |
| DOC-003 | checklists | Break down one task | ✅ |
| DOC-004 | checklists | Check step independently | ✅ |
| DOC-005 | checklists | Project progress feedback | ✅ |
| DOC-006 | creation | Keyboard creation | ✅ |
| DOC-007 | creation | Insert after selection | ✅ |
| DOC-008 | creation | Keyboard project creation | ✅ |
| DOC-009 | creation | Keyboard checklist creation | ✅ |
| DOC-010 | creation | Completion command | ✅ |
| DOC-011 | creation | Cancellation command | ✅ |
| DOC-012 | creation | Log completed item | ✅ |
| DOC-013 | creation | Keyboard reorder | ✅ |
| DOC-014 | clipboard | Paste task batch | ✅ |
| DOC-015 | clipboard | Paste multiline title | ✅ |
| DOC-016 | clipboard | Paste checklist batch | ✅ |
| DOC-017 | clipboard | Normalize pasted bullets | ✅ |
| DOC-018 | clipboard | Bound clipboard batch | ✅ |
| DOC-019 | clipboard | Finder link capture | **PARTIAL** — Finder drag did not insert a URL. The actual drop location could not be verified. |
| DOC-020 | notes | Task notes persistence | ✅ |
| DOC-021 | notes | Project notes persistence | ✅ |
| DOC-022 | notes | Notes bullet indentation | ✅ |
| DOC-023 | notes | Find within note | ✅ |
| DOC-024 | notes | Replace within note | ✅ |
| DOC-025 | notes | Titles stay plain | ✅ |
| DOC-026 | markdown | Inline emphasis | ✅ |
| DOC-027 | markdown | Attention formatting | ✅ |
| DOC-028 | markdown | Heading levels | ✅ |
| DOC-029 | markdown | Quotation and divider | ✅ |
| DOC-030 | markdown | Code punctuation | ✅ |
| DOC-031 | markdown | Markdown task statuses | ✅ |
| DOC-032 | markdown | Markdown reversibility | ✅ |
| DOC-033 | markdown | Visible link syntax | ✅ |
| DOC-034 | scheduling | Today assignment | ✅ |
| DOC-035 | scheduling | Evening assignment | ✅ |
| DOC-036 | scheduling | Future assignment | ✅ |
| DOC-037 | scheduling | Deferred assignment | ✅ |
| DOC-038 | scheduling | Clear schedule | ✅ |
| DOC-039 | scheduling | Independent deadline | ✅ |
| DOC-040 | scheduling | Clear deadline | ✅ |
| DOC-041 | scheduling | Deadline overview | ✅ |
| DOC-042 | lists | Active overlap | ✅ — The baseline omitted a started Today task from Anytime (SYNC-001). The patched build on an isolated VPS mirror returned the same UUID in Today and Anytime through both REST and MCP. An active Anytime control remained visible. [Fix commit](https://github.com/pachamaker/things-cloud-mcp/commit/5d4db6dde5b3dbc2426168c9d07e777ff37e6bfe). |
| DOC-043 | lists | Deferred exclusion | ✅ |
| DOC-044 | lists | Future project hiding | ✅ |
| DOC-045 | lists | Inbox processing | ✅ |
| DOC-046 | lists | Daily grouping | ✅ |
| DOC-047 | lists | Upcoming drag scheduling | **PARTIAL** — On Nov 7, two drag attempts from Nov 11 to Nov 12 left the task under Nov 11 in Upcoming. The VPS mirror still held Nov 11 for the same UUID. A successful drop and its sync remain unverified. |
| DOC-048 | lists | Logged history | ✅ |
| DOC-049 | natural dates | Relative start | ✅ |
| DOC-050 | natural dates | Combined reminder | ✅ |
| DOC-051 | natural dates | Relative deadline | ✅ |
| DOC-052 | natural dates | Ordinal date | ✅ |
| DOC-053 | notifications | Reminder delivery | **PARTIAL** — Things accepted the reminder and the mirror recorded it. Notification Center timed out before delivery could be verified. |
| DOC-054 | notifications | Reminder snooze | **NOT RUN** — Snooze was not attempted because the reminder delivery could not be observed. |
| DOC-055 | notifications | Deadline limitation | ✅ |
| DOC-056 | tags | Create and apply tag | ✅ |
| DOC-057 | tags | Inherited tag filter | ✅ |
| DOC-058 | tags | Conjunctive filter | **PARTIAL** — Command-click acted as single selection in both attempts. Modifier delivery and app behavior could not be isolated. |
| DOC-059 | tags | Global tag search | ✅ |
| DOC-060 | tags | Remove assignment | ✅ |
| DOC-061 | tags | Nested tags | ✅ |
| DOC-062 | tags | Tag ordering | **NOT RUN** — The tag ordering scenario was not executed. The run log gives no reason. |
| DOC-063 | tags | Tag shortcut toggle | ✅ |
| DOC-064 | headings | Heading scope | ✅ |
| DOC-065 | headings | Group selection | ✅ |
| DOC-066 | headings | Heading move | ✅ |
| DOC-067 | headings | Heading duplicate | ✅ |
| DOC-068 | headings | Heading promotion | ✅ |
| DOC-069 | headings | Heading archive | ✅ |
| DOC-070 | moving | Batch filing | ✅ |
| DOC-071 | moving | Heading destination search | ✅ |
| DOC-072 | moving | Create destination while moving | ✅ |
| DOC-073 | moving | Remove parent | ✅ |
| DOC-074 | moving | Area movement | ✅ |
| DOC-075 | moving | Checklist reorder | ✅ |
| DOC-076 | conversion | Checklist promotion | ✅ |
| DOC-077 | templates | Project duplication | ✅ |
| DOC-078 | templates | Task duplication | ✅ |
| DOC-079 | templates | Dates do not shift | ✅ |
| DOC-080 | repeat | Periodic repeat | ✅ |
| DOC-081 | repeat | After completion repeat | ✅ — After the Nov 7 completion, the Nov 8 instance had the same UUID, start date, and template link in the Things for Mac database and the VPS mirror. |
| DOC-082 | repeat | Selected weekdays | ✅ |
| DOC-083 | repeat | Repeat project | ✅ |
| DOC-084 | repeat | Template edits propagate | ✅ |
| DOC-085 | repeat | Pause and resume | ✅ — No instance appeared while paused on Nov 8. After Resume, Things for Mac generated a Nov 8 instance whose UUID, start date, and template link matched the VPS mirror. |
| DOC-086 | repeat | Stop repeating | ✅ |
| DOC-087 | repeat | Deadline lead time | ✅ |
| DOC-088 | search | Immediate title search | ✅ |
| DOC-089 | search | Extended content search | ✅ |
| DOC-090 | search | Checklist search | ✅ |
| DOC-091 | search | Logged search | ✅ |
| DOC-092 | search | Special project views | ✅ |
| DOC-093 | trash | Delete and recover | ✅ |
| DOC-094 | trash | Delete undo | ✅ |
| DOC-095 | windows | Separate list windows | ✅ |
| DOC-096 | windows | Cross-window move | ✅ |
| DOC-097 | windows | Parent window | **PARTIAL** — The project opened, but a separate window was not verified. Computer Use could not perform the documented Option-click. |
| DOC-098 | quick entry | Global capture | **NOT RUN** — The global shortcut did not produce an observed Quick Entry window. Task creation was not reached. |
| DOC-099 | quick entry | Discard capture | ✅ |
| DOC-100 | quick entry | Save capture keyboard | ✅ |
| DOC-101 | quick entry | Autofill source | **NOT RUN** — The Safari Autofill scenario was not executed. The run log gives no reason. |
| DOC-102 | calendar | Local event display | **FAIL** — The test iCloud event was missing from Upcoming after reselecting the calendar and restarting Things. The cause was not established. |
| DOC-103 | calendar | Calendar selection | ✅ |
| DOC-104 | calendar | Calendar local scope | **NOT RUN** — The second Things client was not observed, so per-device calendar behavior could not be checked. |
| DOC-105 | widgets | Widget list and tag | **NOT RUN** — Computer Use could not open the widget gallery or attach to Notification Center. |
| DOC-106 | widgets | Widget completion | **NOT RUN** — Computer Use could not reach an interactive widget to complete a task. |
| DOC-107 | widgets | Widget capture destination | **NOT RUN** — Computer Use could not reach the widget controls to test the capture destination. |
| DOC-108 | shortcuts | Shortcut creation | ✅ |
| DOC-109 | shortcuts | Shortcut query | ✅ |
| DOC-110 | shortcuts | Shortcut edit | ✅ |
| DOC-111 | url scheme | URL creation | ✅ |
| DOC-112 | url scheme | URL project creation | ✅ |
| DOC-113 | url scheme | URL authenticated edit | **NOT RUN** — The authenticated URL edit was not executed. The run log gives no reason. |
| DOC-114 | url scheme | URL navigation | ✅ |
| DOC-115 | applescript | Script creation | ✅ |
| DOC-116 | applescript | Script deadline | ✅ |
| DOC-117 | applescript | Script status | ✅ |
| DOC-118 | share | Plain text export | ✅ |
| DOC-119 | share | List share limitation | ✅ |
| DOC-120 | mail | Email capture | **NOT RUN** — No Mail to Things capture attempt was recorded. |
| DOC-121 | mail | Email constraints | **NOT RUN** — No Mail to Things attempt covering attachment and body limits was recorded. |
| DOC-122 | siri | Voice creation | **NOT RUN** — No Siri task creation attempt was recorded. |
| DOC-123 | siri | Voice schedule | **NOT RUN** — No Siri scheduled task creation attempt was recorded. |
| DOC-124 | spotlight | Spotlight creation | **NOT RUN** — Computer Use timed out while attaching to Spotlight. The Create To-Do action was not reached. |
| DOC-125 | metadata | Creation timestamp | ✅ |
| DOC-126 | cloud | Cross-device propagation | **NOT RUN** — Out of scope. The current test run skips Things Cloud synchronization between clients. |
| DOC-127 | cloud | Offline availability | **BLOCKED** — The offline test required an authorized isolated environment to preserve the current network connection. |
| REG-001 | recurrence | Early completion | ✅ |
| REG-002 | recurrence | Rescheduling choices | ✅ |
| REG-004 | recurrence | Relative-repeat rescheduling | ✅ |
| REG-005 | recurrence | Sync of an early project copy | ✅ — Create Next Copy in Things for Mac produced a distinct project UUID and two distinct child UUIDs. The VPS mirror matched the instance, template link, and both child links. The earlier edit-from-preview attempt changed a template child and generated no copy. |
| REG-007 | recurrence | Batch rule controls | **PARTIAL** — On Nov 7, batch Pause and Resume changed both selected rules in Things. The unselected control remained Paused. Batch Stop and its VPS effect remain unverified. |
| REG-008 | layout | Expanded-item layout | ✅ |
| REG-009 | checklist | Empty checklist editing | ✅ |
| REG-010 | checklist | Whitespace paste | **FAIL** — Pasting one nonblank line with surrounding line breaks created three empty checklist rows. It reproduced after restarting Things 3.24.1 (APP-001). |
| REG-011 | checklist | Checklist additive selection | ✅ |
| REG-012 | tags | Tag suggestion order | **NOT RUN** — The tag suggestion order scenario was not executed. The run log gives no reason. |
| REG-013 | deadline | Deadline color | ✅ |
| REG-014 | search | Search status styling | ✅ |
| REG-015 | search | Search highlight reset | ✅ |
| REG-016 | checklist | Checklist cut/delete | ✅ |
| REG-018 | quick-entry | Capture checklist deletion | ✅ |
| DOC-128 | lifecycle | Reopen completed task | ✅ |
| DOC-129 | lifecycle | Reopen canceled task | ✅ |
| DOC-130 | lifecycle | Reopen project | ✅ |
| DOC-131 | lifecycle | Rename project | ✅ |
| DOC-132 | lifecycle | Rename area | ✅ |
| DOC-133 | lifecycle | Delete project tree | ✅ |
| DOC-134 | lifecycle | Delete area tree | ✅ — Area deletion synced and the project entered Trash. The baseline still returned its child in REST Anytime, MCP Anytime, and MCP search. The patched build on an isolated VPS mirror excluded the same child UUID from all three, while an active control remained visible. [Fix commit](https://github.com/pachamaker/things-cloud-mcp/commit/4cd34e36bd433ff7d28ebd43bcbe24ddd29b8117). |
| DOC-135 | lifecycle | Rename tag | ✅ |
| DOC-136 | lifecycle | Delete tag | **NOT RUN** — The disposable tag deletion scenario was not executed. The run log gives no reason. |
| DOC-137 | lifecycle | Project sidebar order | **PARTIAL** — The sidebar drag changed neither the visible order nor the server indices. A successful move was not established. |
| DOC-138 | lifecycle | Area sidebar order | **PARTIAL** — The sidebar order could not be verified against the mirror because the baseline area indices tied. |
| DOC-139 | lifecycle | Checklist reopen | ✅ |

</details>

### macOS sandbox results (2026-11-07)

On a dedicated Things Cloud sandbox account, the following scenarios passed in both
directions between Things on Mac and the MCP server:

| Scenario | Result |
| --- | --- |
| Create and edit a to-do | ✅ |
| Move a to-do between projects, including from under a heading | ✅ with the fixes in [commit `9c2dec7`](https://github.com/pachamaker/things-cloud-mcp/commit/9c2dec745f604b9be60e9256c3f7528bc536f11b) |
| Complete and reopen a to-do | ✅ |
| Move a to-do to Trash and restore it | ✅ |

For each scenario, we compared the task UUID, affected fields, and a control task across
MCP responses, the VPS mirror, and Things on Mac. After the tested restarts, Things opened
and the checked tasks still appeared once. Moving a scheduled task without specifying
`when` preserved its start date. Moving a task out from under a heading cleared the old
heading, and a separate check confirmed that the task's tag and three checklist items
survived the move and restart.

Search excluded trashed tasks. A direct lookup by UUID could still return `open`
without a Trash flag. The run covered macOS on a sandbox account. iOS and recurring-task writes remain outside this run's coverage. The separate personal VPS smoke test verified ChatGPT OAuth, task lookup and ordinary task creation through to Things.

## Local development

```bash
go build -v -o things-server ./server/
export THINGS_USERNAME='...' THINGS_PASSWORD='...'   # sandbox account, never your real one
export DATA_DIR="$PWD/.data"   # SQLite cache things-upstream.db; default /data
export ENABLE_WRITES=true      # write tools are off unless this is true
export INSECURE_NO_AUTH_LOCAL_ONLY=true   # no OAuth; listens on 127.0.0.1 only
export THINGS_TIMEZONE=Europe/Moscow   # owner's IANA zone; "today" is the UTC day if unset
./things-server

go test -race ./...
```

## What changed in this fork

This fork started from the archived [mattydsmith/things-cloud-mcp](https://github.com/mattydsmith/things-cloud-mcp/tree/3164e8a5e09423ff7b1a77db160c15ff59150bf5). The comparison below covers [v2.0.1](https://github.com/pachamaker/things-cloud-mcp/tree/v2.0.1).

| Area | Original MCP | This fork |
| --- | --- | --- |
| Remote access | Fly.io setup with a shared API key option | VPS deployment with owner-scoped OAuth for MCP. Writes are off by default. ChatGPT web sign-in, task lookup, and ordinary Inbox creation were verified with Pocket ID. |
| Task views | The older server and embedded SDK supplied the list logic | Today uses the owner's time zone, labels This Evening, and accounts for dismissed deadlines. Today and Anytime can both contain an active task where Things does. Project reads include to-dos under headings. |
| Write safety | Create and edit exposed a `repeat` argument | Writes validate the target and references against a fresh mirror. Existing series can be read. Creating or changing recurrence and writing to its templates or instances are blocked. |
| Sync and deployment | A copy of the SDK was embedded in the repository | The MCP server uses a pinned Go module. It serializes sync operations, backs off on rate limits, and rebuilds the mirror after a cloud history reset. Tag builds publish Linux amd64 and arm64 images to GHCR. |

### SDK changes used by this release

The move to [arthursoares/things-cloud-sdk v0.6.0](https://github.com/arthursoares/things-cloud-sdk/tree/v0.6.0) brought in support for reading `Task7` and replaying older mirrors. Those improvements came from upstream. The release pins [our SDK fork at `4d63f48`](https://github.com/pachamaker/things-cloud-sdk/commit/4d63f48f49dc) through a Go module replacement. It adds three fixes on top of v0.6.0:

| SDK change | What it enables |
| --- | --- |
| Persist recurrence rule and template link (`rr`, `rt`) | The MCP can identify templates and instances, hide templates from lists, and block writes to series. [Upstream PR #40](https://github.com/arthursoares/things-cloud-sdk/pull/40) |
| Persist start bucket, deadline suppression, and Today reference (`sb`, `dds`, `tir`) | The MCP can separate This Evening, honor dismissed deadlines, and classify Today using the data saved by Things. [Upstream PR #41](https://github.com/arthursoares/things-cloud-sdk/pull/41) |
| Handle malformed deletion records without stalling sync | Apply deletions with a valid target. If the target is missing or invalid, record the skipped deletion and advance the sync cursor. Invalid task payloads still stop sync. [Upstream PR #42](https://github.com/arthursoares/things-cloud-sdk/pull/42) |

The three fixes ship in the pinned fork. The upstream PRs were open when checked on 2026-11-09.

### Heading placement (KI-45, local implementation — not release-verified)

`things_create_task` and `things_edit_task` accept an optional `heading` UUID.
The owning project is inferred from the heading; if `project` is supplied it must
match. A heading must be open, not trashed, and belong to one open, non-trashed,
non-repeating project. `parent_task` and `area` cannot be combined with `heading`.

A heading-only edit preserves scheduling (including Inbox), deadlines, tags,
notes and ordering by omitting those fields from the update. Explicit edits to
these fields still apply. A new task with a heading defaults to Anytime unless
`when` is given. To leave a heading, use the existing `project` move without
`heading`; `heading: "none"` is not supported.

Offline tests verify the MCP contract and payloads only. **Do not release this
write capability until a native sandbox capture confirms heading assignment
(`agr`/`pr`/`ar`/ordering) and the sandbox round trip has been checked on Mac and
iOS.** The SDK CLI is an implementation reference, not that evidence. No real
account is used by these tests.
