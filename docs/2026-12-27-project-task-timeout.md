# Project task page timeout in v4.7.0

**Closed on 2026-12-27** after production verification of [v4.7.1](https://github.com/pachamaker/things-cloud-mcp/releases/tag/v4.7.1) at `d4afaeb`.

## Impact and diagnosis

On v4.7.0, repeated calls to `things_list_project_tasks` for one project with
`limit=10` returned `read_failed` with `context deadline exceeded`. Disabling
`include_names` also timed out. Another project responded successfully.

On a synthetic SQLite mirror, the recursive inherited-trash query scanned
non-deleted tasks twice per hidden ancestor. Project pages also run this query
for heading metadata. The old SQL reproduced the timeout locally. The production
query plan was not captured.

[PR #59](https://github.com/pachamaker/things-cloud-mcp/pull/59) materializes
project and heading links once per SQL statement so SQLite can index the parent.
Recursive UNION still deduplicates cycles. This uses temporary space and can
slow reads with very few trashed items. The 10-second SQL deadline is unchanged.
[PR #60](https://github.com/pachamaker/things-cloud-mcp/pull/60) adjusted only
the synthetic fixture for race-instrumented CI. The old SQL still timed out.

## Production verification

Times below are elapsed milliseconds measured at the MCP caller, including
transport. The first call is included. These samples describe one deployment
and do not establish a latency target.

| include_names | First | Second | Third | Median | Page 2 |
|---|---:|---:|---:|---:|---:|
| true | 3717 | 2080 | 1856 | 2080 | 1717 |
| false | 2505 | 2390 | 1941 | 2390 | 1460 |

All six first-page calls returned the same ten tasks in order and the same
heading metadata. Following each mode's revision and offset returned four
more tasks. Both modes covered 14 distinct tasks in identical order, with
23 headings. Related names matched their IDs.

### Other reads

Each row is one pair of first-page requests. Totals, task order and shared
fields matched across modes. The inbox was empty. Search used two different
query selectivities. These checks sampled pages and did not traverse the
entire account.

| Tool | Names enabled (ms) | Names disabled (ms) |
|---|---:|---:|
| `things_list_today` | 1852 | 1729 |
| `things_list_anytime` | 1814 | 1396 |
| `things_list_inbox` | 1587 | 1404 |
| `things_list_upcoming` | 1734 | 1569 |
| `things_list_someday` | 1748 | 1957 |
| `things_list_completed` | 1470 | 1438 |
| `things_list_area_tasks` | 1516 | 1869 |
| `things_list_projects` | 1958 | 1877 |
| `things_list_all_tasks` | 2419 | 1792 |
| `things_search_tasks` (narrow) | 1720 | 3448 |
| `things_search_tasks` (broad) | 1579 | 1787 |

Some totals differed from the earlier v4.7.0 snapshot. Individual reads
confirmed two completed tasks, a completed project and a removed schedule date.
The container remained healthy with zero restarts. Its logs showed no deadline
errors, panics or sync failures during verification. All production MCP checks
were read-only.

## Reopening criteria

Reopen if the same page times out again, pagination loses or duplicates a
task, or switching name resolution changes membership. Record the version,
limit, offset, elapsed time and error code without account data. Check sync
and SQL times separately. Reproduce offline with
`TestKI19ProjectPageWithLargeTrash` and `BenchmarkKI19Trash`.

Related records include [KI-19](known-issues.md#p2--quality) and
[ADR-0008](adr/0008-bounded-mcp-reads.md).
