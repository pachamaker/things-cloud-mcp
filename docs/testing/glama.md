# Offline MCP inspection for Glama

The normal Dockerfile serves Streamable HTTP at `/mcp`. It validates authentication
and syncs Things Cloud before listening. The local-only HTTP option still requires
an account. Never enter Things credentials or production OAuth settings in a
directory build test.

The separate [demo Dockerfile](../../deploy/glama/Dockerfile) builds with the
`glama` tag. The binary advertises an offline demo over stdio. It uses the same
MCP handlers as the write-enabled server, with write access limited to synthetic
history in that process. The SDK talks only to an in-memory transport at
`https://things.invalid`. Other targets, including loopback, are refused. Each
launch creates a private temporary SQLite mirror with a new demo project.
Dates use UTC. No HTTP listener, user configuration or persistent volume is needed.
Use synthetic inputs only. The regular image has no runtime toggle for this mode.

## Local check

From the repository root with Go, Docker BuildKit and Python 3 on Linux or macOS,
run the following commands. Building downloads pinned dependencies. Both test
containers run without networking, with a read-only root and a temporary /tmp.

```sh
go test -race -tags glama -run '^TestOffline' ./server
docker build -f deploy/glama/Dockerfile -t things-glama:local .
python3 scripts/check-glama.py things-glama:local
```

The Go tests compare the tool names returned by stdio and authorized HTTP and
check transport rejection. The container check initializes MCP, lists tools,
reads a project, updates its deadline and verifies the result. A second container
must start with a different project and no deadline. This checks local behavior
only. It cannot establish native Things compatibility or a directory score.

## External verification requires separate approval

1. Inspect [Dockerfile settings](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/admin/dockerfile)
   and existing build logs. Confirm Glama accepts a clearly labeled synthetic demo
   for inspection and supports the build steps above. If it requires a live service,
   stop and ask Glama for an inspection-only path.
2. Check auto-release settings before any build. The candidate uses the repository
   root as context, the demo Dockerfile, stdio and CMD `/usr/local/bin/things-demo`.
   No arguments, credentials, placeholders, ports or storage mounts are required.
   A file in Git alone does not configure the dashboard.
3. After approval, run a build test and record its ID, revision, startup output,
   initialize response and tool list. Compare against the local check.
   Keep the [release step](https://glama.ai/blog/2026-03-15-how-to-make-a-release)
   separate. A Glama release can be deployed by users. Never publish this demo
   as a working connection to their Things account.
4. Check the [public schema](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/schema)
   and [tool definition score](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/admin/tdqs).
   Record pending evaluation separately from discovery and maintenance ratings.
   See the [Glama FAQ](https://glama.ai/mcp/faq) for score prerequisites.
