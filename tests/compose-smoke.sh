#!/usr/bin/env bash
set -Eeuo pipefail
umask 077

: "${THINGS_SANDBOX_USERNAME:?}" "${THINGS_SANDBOX_PASSWORD:?}"
tmp=$(mktemp -d)
project="compose-smoke-${GITHUB_RUN_ID:-$$}-${GITHUB_RUN_ATTEMPT:-1}"
q=(docker compose -p "$project-local" -f compose.quickstart.yaml -f "$tmp/local.yaml")
v=(docker compose -p "$project-vps" -f deploy/compose.vps.yaml -f "$tmp/vps.yaml")
stage=setup
trap 'echo "COMPOSE_FAILED stage=$stage" >&2' ERR
trap '"${q[@]}" down -v >/dev/null 2>&1 || true; "${v[@]}" down -v >/dev/null 2>&1 || true; rm -rf -- "$tmp"' EXIT

# Workflow runs in a fresh checkout. Refuse to overwrite any local config.
for file in secrets/sandbox.env deploy/secrets/things.env deploy/secrets/pocket-id.env deploy/Caddyfile; do
  test ! -e "$file"
done
mkdir -p secrets deploy/secrets
touch secrets/sandbox.env deploy/secrets/things.env
printf 'ENCRYPTION_KEY=%s\n' "$(openssl rand -base64 32)" > deploy/secrets/pocket-id.env
cat > deploy/Caddyfile <<'CADDY'
:80 {
    reverse_proxy pocket-id:1411
}
CADDY
cat > "$tmp/local.yaml" <<'YAML'
services:
  things-mcp:
    environment:
      THINGS_USERNAME: "${THINGS_SANDBOX_USERNAME:?}"
      THINGS_PASSWORD: "${THINGS_SANDBOX_PASSWORD:?}"
YAML
cat > "$tmp/vps.yaml" <<'YAML'
services:
  caddy:
    ports: !reset []
  things-mcp:
    environment:
      THINGS_USERNAME: "${THINGS_SANDBOX_USERNAME:?}"
      THINGS_PASSWORD: "${THINGS_SANDBOX_PASSWORD:?}"
      ENABLE_WRITES: "false"
      INSECURE_NO_AUTH_LOCAL_ONLY: "true"
  pocket-id:
    environment:
      APP_URL: https://auth.example.com
YAML

stage=config
"${q[@]}" config --quiet >"$tmp/log" 2>&1
"${v[@]}" config --format json >"$tmp/config" 2>"$tmp/log"
python3 -c 'import json,sys; assert all(not x.get("ports") for x in json.load(open(sys.argv[1]))["services"].values())' "$tmp/config"

stage=quickstart
"${q[@]}" run --build --rm -T inbox >"$tmp/inbox" 2>"$tmp/log"
python3 - "$tmp/inbox" <<'PY'
import json
import sys
from pathlib import Path

try:
    raw = Path(sys.argv[1]).read_text()
    # Compose can print build progress before curl's JSON or SSE response.
    replies = []
    for line in raw.splitlines():
        if line.startswith("data:"):
            line = line[5:].lstrip()
        try:
            candidate = json.loads(line)
        except json.JSONDecodeError:
            continue
        if isinstance(candidate, dict) and candidate.get("jsonrpc") == "2.0" and candidate.get("id") == 1:
            replies.append(candidate)
    if len(replies) != 1 or "result" not in replies[0]:
        sys.exit(f"Missing MCP result; matched replies={len(replies)}")
    reply = replies[0]["result"]
    page = json.loads(reply["content"][0]["text"])
    returned, total = page["returned"], page["total"]
    assert not reply.get("isError")
    assert type(returned) is int and type(total) is int
    assert 0 <= returned == len(page["items"]) <= min(5, total)
except Exception:
    sys.exit("Invalid MCP page; raw output withheld.")
print(f"QUICKSTART_OK returned={returned} total={total}")
PY
"${q[@]}" down -v >"$tmp/log" 2>&1

stage=vps_pull
for service in caddy things-mcp pocket-id; do
  if ! "${v[@]}" pull "$service" >"$tmp/log" 2>&1; then
    reason=unknown
    if grep -qiE 'denied|unauthorized' "$tmp/log"; then reason=registry_access; fi
    if grep -qiE 'manifest unknown|not found' "$tmp/log"; then reason=image_not_found; fi
    printf 'COMPOSE_FAILED stage=vps_pull service=%s reason=%s\n' "$service" "$reason" >&2
    exit 1
  fi
done
stage=vps_start
if ! "${v[@]}" up -d --wait --wait-timeout 300 >"$tmp/log" 2>&1; then
  "${v[@]}" ps -a --format '{{.Service}} state={{.State}} health={{.Health}} exit={{.ExitCode}}'
  for service in caddy things-mcp pocket-id; do
    "${v[@]}" logs --no-color "$service" >"$tmp/service-log" 2>&1 || true
    for kind in 'permission denied' 'read-only file system' 'APP_URL' 'ENCRYPTION_KEY' 'bind:' '429'; do
      if grep -qiF "$kind" "$tmp/service-log"; then
        printf 'VPS_DIAGNOSTIC service=%s matched=%s\n' "$service" "$kind"
      fi
    done
  done
  echo 'COMPOSE_FAILED stage=vps_start' >&2
  exit 1
fi
stage=vps_mcp_health
"${v[@]}" exec -T things-mcp /usr/local/bin/things-server healthcheck >"$tmp/log" 2>&1
stage=vps_caddy_proxy
"${v[@]}" exec -T caddy wget -q -O /dev/null http://caddy/.well-known/openid-configuration >"$tmp/log" 2>&1
echo 'VPS_SMOKE_OK mcp_health=pass caddy_to_pocket_id=pass published_ports=0'
