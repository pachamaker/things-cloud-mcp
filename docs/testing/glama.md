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
reads a project, then sets, changes and clears its deadline. Each step checks
the stored value. Repeating a change or clear must return `unchanged`. A second container
must start with a different project and no deadline. This checks local behavior
only. It cannot establish native Things compatibility or a directory score.

## Glama Admin field guide

[glama.json](../../glama.json) lists the GitHub maintainer according to
[Glama's metadata format](https://glama.ai/blog/2025-07-08-what-is-glamajson).
It grants no Things access and configures no build. The dashboard generates
its own Dockerfile. It cannot directly use the local demo Dockerfile.

[admin.json](../../deploy/glama/admin.json) is a copy-by-field reference for
[Admin → Dockerfile](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/admin/dockerfile).
Do not paste the whole file into any field. Save the original settings before
editing. Use these values only for an approved synthetic build test.

| Dashboard field | Value |
| --- | --- |
| Base image | `debian:trixie-slim` |
| Node.js and Python | Leave the dashboard defaults |
| Build steps | `["sh deploy/glama/build.sh"]` |
| CMD arguments | `["./things-demo"]` |
| Environment variables JSON schema | `{"type":"object","properties":{},"additionalProperties":false}` |
| Placeholder parameters | `{}` |
| Diagnostic files | Leave blank |
| Pinned commit SHA | A reviewed commit on the default branch containing both the demo and the build script |

Replace the entire environment schema for this test. The existing required
`THINGS_USERNAME` and `THINGS_PASSWORD` fields conflict with empty placeholders.
Never substitute working credentials. The command uses stdio with no HTTP port.

The [build script](../../deploy/glama/build.sh) assumes the repository root is
the writable working directory during build and the startup directory at runtime.
It needs curl, CA certificates, tar, gzip, sha256sum and an executable temporary
directory. Glama's Go example uses curl. Check the generated preview for these
prerequisites. The build downloads Go from [go.dev](https://go.dev/dl/), checks
the Linux amd64 or arm64 archive against a pinned SHA-256, and compiles only the
`glama` target. Update both checksums and the version when upgrading the
`go.mod` toolchain. Build-time downloads require network access. Runtime is offline.

## External verification requires separate approval

1. After merge, check that Glama sees the intended default-branch SHA. A PR
   branch cannot be selected in the pin field. Check [Releases](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/admin/releases)
   and ensure Auto-Release is off before testing. If it is on, obtain approval
   before changing it. Keep it off while the demo configuration is in place.
2. Check that the generated preview has no validation errors. Use **Build**
   only. **Build & Release** also publishes. Record the build ID, commit,
   startup logs, initialize response and discovered tool names. Compare with
   the local check for the same revision. Restore the original configuration
   and verify it before restoring any automatic publishing.
3. Check the [public schema](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/schema).
   A successful build alone does not queue [TDQS](https://glama.ai/mcp/servers/pachamaker/things-cloud-mcp/admin/tdqs).
   [Glama requires a published release](https://glama.ai/mcp/faq) for tool
   definition and server coherence ratings. Discovery and maintenance are separate.
4. A [published release](https://glama.ai/blog/2026-03-15-how-to-make-a-release)
   can be deployed by users. Confirm with Glama whether synthetic inspection is
   supported and obtain separate publication approval. Never present this demo
   as a working connection to a Things account.
