# MCP tool reference

## MCP tools

Once connected, an MCP client can use the supported operations below:

- **Browse your views** — Today, Inbox, Anytime, Someday, Upcoming, All Tasks, by Project, by Area, Completed (with date filters)
- **Look things up** — get any task, area, or tag; search by title or note content
- **Create** — tasks (with notes, dates, deadlines, project, tags), projects, areas, tags, headings, and checklist items
- **Edit** — title, notes, dates, deadlines, project, area, and tags (recurrence is not supported and repeating to-dos are read-only, see below)
- **Organise** — move tasks between Today, Anytime, Someday, and Inbox
- **Close & restore** — complete, cancel, reopen, trash or restore eligible to-dos. Complete or reopen checklist items. Project cancellation and completion are handled in Things.

<details>
<summary>Full tool reference</summary>

### Bounded reads (since v4.0.0)

Collection reads now return `{items, returned, total, has_more, next_offset, revision,
today, timezone, page_limited_by}`. The default page size is **25**, maximum **100**.
Each read's compact JSON text is capped at **24 KiB** and can end a page earlier.
Continue only as needed with `next_offset` and the returned `revision`. On
`stale_page`, restart at offset zero and replace previous pages. Notes are omitted
from list/search cards and represented by `has_note`.

At most four collection calls may run or wait for sync at once. Retry
`read_busy` after outstanding reads finish. Search accepts up to 4,096 UTF-8
bytes of query text. If the selected scope exceeds 20,000 eligible tasks or
16 MiB of titles and notes, `search_budget_exceeded` returns no partial results.
Narrow the scope or use a project or area list. Reducing the page size does
not reduce the work required for an exact match count.

Use `things_get_task` for normal full detail and `things_get_task_text` to retrieve
an oversized title/note in chunks. Search supports `scope=open|completed|all`.
This is a breaking contract change after v3.0.0, including rejection of `limit=0`.
See [migration, examples and verification](testing/bounded-mcp-reads.md).

### Read tools

| Tool | Description | Parameters |
|------|-------------|------------|
| `things_list_today` | Today view: start date today or earlier (overdue and scheduled-date-arrived to-dos), placed in Today, or no start date with a deadline today or earlier that was not dismissed from Today; This Evening to-dos come last with `"evening": true`; "today" is the day in `THINGS_TIMEZONE` (UTC if unset) | `limit`, `offset`, `revision` |
| `things_list_inbox` | Tasks in the inbox | `limit`, `offset`, `revision` |
| `things_list_anytime` | Tasks in Anytime | `limit`, `offset`, `revision` |
| `things_list_someday` | Tasks in Someday (deferred, no start date) | `limit`, `offset`, `revision` |
| `things_list_upcoming` | Tasks in Upcoming (start date after today) | `limit`, `offset`, `revision` |
| `things_list_all_tasks` | All open tasks | `limit`, `offset`, `revision` |
| `things_list_projects` | All projects | `limit`, `offset`, `revision` |
| `things_list_areas` | All areas | `limit`, `offset`, `revision` |
| `things_list_tags` | All tags | `limit`, `offset`, `revision` |
| `things_list_project_tasks` | To-dos in a project, those under its headings included: first the to-dos directly in the project, then each heading's in heading order; to-dos under a heading carry `heading_id` and `heading_title`. Each page adds `headings` (UUID/title in heading order), including empty and archived headings, excluding trash. Pagination counts tasks only | `project_uuid`, `limit`, `offset`, `revision` |
| `things_list_area_tasks` | Tasks in an area | `area_uuid`, `limit`, `offset`, `revision` |
| `things_list_completed` | Completed tasks with paginated date filtering | `limit`, `offset`, `revision`, `completed_after`, `completed_before` |
| `things_list_checklist_items` | Checklist items for a task | `task_uuid`, `limit`, `offset`, `revision` |
| `things_get_task` | Get a single task | `uuid` |
| `things_get_task_text` | Read complete task title/note in bounded Unicode chunks | `uuid`, `field`, `limit`, `offset`, `revision` |
| `things_get_area` | Get a single area | `uuid` |
| `things_get_tag` | Get a single tag | `uuid` |

### Related names (KI-14)

`things_get_task` includes available `project_title`, `area_title` and
`tag_titles` alongside direct IDs. Task and project lists and search stay
compact unless you pass `include_names: true`. Keep that flag unchanged
across pages. On subtasks, the legacy `project_id` can identify a parent
to-do. Named responses repeat that ID in `parent_task_id` and omit
`project_title` in this case. No area is inferred from a project.

Tag titles follow the order of `tags`. The entire title array is omitted
if any tag cannot be resolved. Names over 1024 UTF-8 bytes and optional
enrichment that would crowd out the original text may be omitted. Use
the IDs for authoritative lookups.

### Write tools

| Tool | Description | Parameters |
|------|-------------|------------|
| `things_create_task` | Create a task | `title` (req), `note`, `when`, `deadline`, `project`, `heading` (disabled pending KI-45), `parent_task`, `tags` or `tag_names` |
| `things_create_project` | Create a project | `title` (req), `note`, `when`, `deadline`, `area` |
| `things_update_project` | Set or clear the deadline of an open, non-repeating project outside Trash. | `project_uuid` (req), `deadline` (req) |
| `things_move_project` | Move an open project to the beginning of an existing Area and return its verified placement. A project already there keeps its position. | `project_uuid`, `area_uuid` |
| `things_create_heading` | Create a heading in a project | `title` (req), `project` (req), optional guarded `request_id` and `expected_version` |
| `things_edit_heading` | Rename a heading when protocol support is verified | `heading_uuid`, `title`, `request_id`, `expected_version` |
| `things_delete_heading` | Move an empty heading to Trash. Transfer before trash requires verified protocol support. | `heading_uuid`, `request_id`, `expected_version`, optional `move_to` |
| `things_reorder_headings` | Set heading order when protocol support is verified | `project_uuid`, `ordered_uuids`, `request_id`, `expected_version` |
| `things_reorder_tasks` | Set task order in a project or heading when protocol support is verified | `project_uuid`, optional `heading_uuid`, `ordered_uuids`, `request_id`, `expected_version` |
| `things_create_area` | Create an area | `title` (req), `tags` or `tag_names` |
| `things_create_tag` | Create a tag | `title` (req), `shorthand`, `parent` |
| `things_edit_task` | Edit a task | `uuid` (req), `title`, `note`, `when`, `deadline`, `project`, `heading` (disabled pending KI-45), `parent_task`, `area`, `tags` or `tag_names`, optional guarded `request_id` and `expected_version` |
| `things_complete_task` | Complete a task | `uuid` |
| `things_cancel_task` | Cancel an open, non-repeating to-do and confirm `canceled` after sync. Repeating the request for an already canceled to-do skips the write. | `uuid` |
| `things_uncomplete_task` | Reopen a completed or canceled task | `uuid` |
| `things_trash_task` | Move to trash. A heading must be empty, including of archived, recurring or trashed members. | `uuid` |
| `things_untrash_task` | Restore from trash | `uuid` |
| `things_move_to_today` | Schedule for today | `uuid` |
| `things_move_to_anytime` | Move to anytime | `uuid` |
| `things_move_to_someday` | Move to someday | `uuid` |
| `things_move_to_inbox` | Move to inbox | `uuid` |

Cancellation rejects completed and trashed to-dos, including to-dos inside a
trashed project or heading. If another client updates history before the
commit, reread the to-do before retrying. Older sparse tasks without explicit
recurrence markers may fail Task7 preflight before a commit is sent.

### Search tools

| Tool | Description | Parameters |
|------|-------------|------------|
| `things_search_tasks` | Search titles and notes with open/completed/all scope | `query`, `scope`, `limit`, `offset`, `revision` |

### Checklist item tools

| Tool | Description | Parameters |
|------|-------------|------------|
| `things_create_checklist_item` | Add a checklist item to a task | `title` (req), `task_uuid` (req) |
| `things_complete_checklist_item` | Complete a checklist item | `uuid` |
| `things_uncomplete_checklist_item` | Reopen a checklist item | `uuid` |
| `things_delete_checklist_item` | Delete a checklist item | `uuid` |

### Parameter reference

#### `when` — Task scheduling

| Value | Effect |
|-------|--------|
| `today` | Today view |
| `anytime` | Anytime view (triaged, no date) |
| `someday` | Someday view (deferred) |
| `inbox` | Inbox (default for new tasks) |
| `none` | Strip dates without moving the task (edit only) |
| `YYYY-MM-DD` | Future date → Upcoming; today/past → Today |

#### Assign existing tags (KI-12)

On task creation, task editing and area creation, use either comma-separated
UUIDs in `tags` or a JSON array such as `"tag_names": ["Home", "Mac, iOS"]`.
Supply 1–100 distinct, nonblank names of up to 1024 UTF-8 bytes each. Matching
ignores case and otherwise uses the exact title, including spaces and commas.
Partial matches are suggestions only. Unknown or ambiguous names reject the
entire operation. Use `things_list_tags` and UUIDs to disambiguate. No tag
is created automatically.

**Editing replaces the full tag set.** Omit both arguments to keep it unchanged.
Send tag edits separately from guarded moves. After a conflict, refresh the
task and tags before deciding whether to retry.

#### `deadline` — Hard deadlines

| Value | Effect |
|-------|--------|
| `YYYY-MM-DD` | Set a hard deadline |
| `none` | Clear an existing deadline (edit only) |

For `things_update_project`, supply only `project_uuid` and `deadline`. The date
must be today or later in the owner's timezone and before year 4000 (Things
reserves far-future dates). Use `none` to remove the deadline. The tool returns
`project_uuid`, `deadline` and `status` (`updated` after verification or
`unchanged` if no write was needed). The start date and child tasks stay intact.
After a conflict or uncertain result, reread the project before retrying.

#### Recurring tasks — readable, writes disabled

Recurrence cannot be set, changed or removed through this server. The tool schemas omit
`repeat`. Both `things_create_task` and `things_edit_task` reject any non-empty value,
including `"none"`, before writing. Recurrence writes have corrupted Things on macOS and iOS
(incident 2026-08-18, KI-01). Set up or remove recurrence in the Things app. Background:
[`docs/known-issues/repeat-disabled.md`](known-issues/repeat-disabled.md).

Repeating to-dos and projects are read-only. Things keeps the rule on a hidden template
and lists the items it generates. The server's lists never include templates (KI-05), so
`things_list_upcoming` lacks the next occurrence the Things app shows there ("18 Oct",
"Waiting"; KI-36). Task output marks `repeating: "template"` (reachable through
`things_get_task`) or `repeating: "instance"`. Completing, reopening, editing, moving, trashing or restoring
either, or changing its checklist, is refused before anything is written (KI-01); do it
in the Things app.

</details>

## HTTP endpoints

| Endpoint | Description |
|----------|-------------|
| `/mcp` | MCP over Streamable HTTP. Remote requests require an OAuth access token. |
| `GET /` | Public health check |
| `GET /.well-known/oauth-protected-resource/mcp` | Public OAuth protected-resource metadata |

Upgrading from a release with REST support? Remove `ENABLE_REST_API` from your
configuration. Former `/api/*` routes return `404`. Migrate scripts that use those
routes to MCP tool calls before upgrading.

See [how MCP tools sync with Things Cloud](endpoints-and-things-cloud.md).

### Task state and project order

Task summaries and detail report `index` (Things Cloud's container index),
`schedule_state` (`inbox`, `anytime`, `someday`, `scheduled` or `unknown`),
and `recurrence_kind` (`none`, `template` or `instance`). Scheduling state
describes stored placement. A separate Things view such as Today can include
items from more than one schedule state.

Task detail and project task listings resolve `project_id` through the heading
when Things stores only a heading link on the task.

Task detail also reports effective `in_trash` and `trash_source`
(`none`, `direct` or `inherited`). Completion status is independent of
trash membership. For example, an open task can inherit trash membership
from its project. Collections that exclude Trash omit these items.

When trashing an empty heading, a concurrent history change can abort the
write. Reread the heading and confirm its state before retrying. Heading
assignment and project reordering are governed by the protocol evidence
requirements in [KI-45 and the project triage notes](known-issues.md).

### Guarded project writes

Use a fresh `things_get_task` detail `version` for heading rename, empty
heading deletion, or guarded task relocation. For ordering or guarded heading
creation use `revision` from `things_list_project_tasks`. Pass the value as
`expected_version` and choose one stable `request_id` for the intended write.
For `things_edit_task`, the guarded form accepts a move via `project` or
`heading`. Send text, date and tag edits as separate calls.

After a timeout, retry with the **original request ID, version and arguments**.
The server stores the request in the data directory before attempting a commit.
A replay reconciles the original history slot and never rebases the action
automatically. If the slot contains a different confirmed commit, reread the
target before choosing a new request ID. Keep the request ledger alongside the
data directory across restarts. Like the local mirror, it can contain heading
titles. Heading creation through the legacy signature can still create duplicates
when the client repeats an ambiguous request without a request ID.

The real Cloud writer currently supports guarded moves into a project without
a heading and guarded trash of an empty heading. Changing order, renaming a
heading, transferring tasks as part of heading deletion, guarded heading
assignment, and guarded heading creation return a protocol limitation until
their specific write shapes are validated. Unguarded heading assignment is also refused (KI-45). The test binary exercises candidate
encoders against in-memory fake Cloud. No setting enables them in the server.
