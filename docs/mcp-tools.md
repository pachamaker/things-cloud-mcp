# MCP tool reference

## MCP tools (36)

Once connected, an MCP client can use the supported operations below:

- **Browse your views** — Today, Inbox, Anytime, Someday, Upcoming, All Tasks, by Project, by Area, Completed (with date filters)
- **Look things up** — get any task, area, or tag; search by title or note content
- **Create** — tasks (with notes, dates, deadlines, project, tags), projects, areas, tags, headings, and checklist items
- **Edit** — title, notes, dates, deadlines, project, area, and tags (recurrence is not supported and repeating to-dos are read-only, see below)
- **Organise** — move tasks between Today, Anytime, Someday, and Inbox
- **Complete & restore** — complete or reopen tasks and checklist items; trash and untrash

<details>
<summary>Full tool reference</summary>

### Bounded reads (next major release)

Collection reads now return `{items, returned, total, has_more, next_offset, revision,
today, timezone, page_limited_by}`. The default page size is **25**, maximum **100**.
Each read's compact JSON text is capped at **24 KiB** and can end a page earlier.
Continue only as needed with `next_offset` and the returned `revision`. On
`stale_page`, restart at offset zero and replace previous pages. Notes are omitted
from list/search cards and represented by `has_note`.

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

### Write tools

| Tool | Description | Parameters |
|------|-------------|------------|
| `things_create_task` | Create a task | `title` (req), `note`, `when`, `deadline`, `project`, `heading`, `parent_task`, `tags` |
| `things_create_project` | Create a project | `title` (req), `note`, `when`, `deadline`, `area` |
| `things_create_heading` | Create a heading in a project | `title` (req), `project` |
| `things_create_area` | Create an area | `title` (req), `tags` |
| `things_create_tag` | Create a tag | `title` (req), `shorthand`, `parent` |
| `things_edit_task` | Edit a task | `uuid` (req), `title`, `note`, `when`, `deadline`, `project`, `heading`, `parent_task`, `area`, `tags` |
| `things_complete_task` | Complete a task | `uuid` |
| `things_uncomplete_task` | Reopen a completed task | `uuid` |
| `things_trash_task` | Move to trash | `uuid` |
| `things_untrash_task` | Restore from trash | `uuid` |
| `things_move_to_today` | Schedule for today | `uuid` |
| `things_move_to_anytime` | Move to anytime | `uuid` |
| `things_move_to_someday` | Move to someday | `uuid` |
| `things_move_to_inbox` | Move to inbox | `uuid` |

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

#### `deadline` — Hard deadlines

| Value | Effect |
|-------|--------|
| `YYYY-MM-DD` | Set a hard deadline |
| `none` | Clear an existing deadline (edit only) |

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
