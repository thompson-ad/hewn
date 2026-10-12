#!/usr/bin/env bash
# Smoke-test the real binary (design §10.7; `make smoke`; CI).
#
# Builds hewn for this machine, starts `hewn serve` in development mode with a
# dev token on a free loopback port and a database in a temporary directory,
# then checks: /up answers `ok <version>`; / serves the landing page with the
# MCP URL; both metadata documents; /mcp without a token is 401 with
# resource_metadata; tools/list returns one tool per snapshot file; `hewn user
# add` and `user list` work against the same database; SIGTERM exits 0 within 10s.
set -euo pipefail

cd "$(dirname "$0")/.."

tmp=$(mktemp -d)
pid=""
cleanup() {
	if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then kill -KILL "$pid" 2>/dev/null || true; fi
	rm -rf "$tmp"
}
trap cleanup EXIT

fail() {
	printf 'smoke: FAIL: %s\n' "$*" >&2
	if [ -f "$tmp/serve.log" ]; then
		echo "--- server log ---" >&2
		cat "$tmp/serve.log" >&2
	fi
	exit 1
}
pass() { printf 'smoke: ok   %s\n' "$*"; }

bin=$tmp/hewn
go build -o "$bin" ./cmd/hewn
version=$("$bin" version)
token=$(od -An -tx1 -N16 /dev/urandom | tr -d ' \n')
public=http://127.0.0.1:8080 # nominal: the metadata and the landing page name it; the server listens elsewhere
expected_tools=$(find internal/mcpserver/testdata/tools -name '*.json' | wc -l | tr -d ' ')

export HEWN_ENV=development
export HEWN_ADDR=127.0.0.1:0
export HEWN_DB_PATH=$tmp/hewn.db
export HEWN_PUBLIC_URL=$public
export OAUTH_ISSUER=http://127.0.0.1:9 # nothing listens there: the JWKS fetch fails fast and is logged
export HEWN_DEV_TOKEN=$token
export HEWN_LOG_LEVEL=info

"$bin" serve 2>"$tmp/serve.log" &
pid=$!

addr=""
for _ in $(seq 1 100); do
	addr=$(sed -n 's/.*"msg":"listening","addr":"\([^"]*\)".*/\1/p' "$tmp/serve.log" | head -n 1)
	[ -n "$addr" ] && break
	kill -0 "$pid" 2>/dev/null || fail "serve exited before listening"
	sleep 0.1
done
[ -n "$addr" ] || fail "serve did not log a listening address within 10s"
base=http://$addr
pass "serve listening on $addr"

up=$(curl -fsS "$base/up") || fail "/up did not answer 200"
[ "$up" = "ok $version" ] || fail "/up answered '$up', want 'ok $version'"
pass "/up answers ok $version"

landing=$(curl -fsS -D "$tmp/landing.headers" "$base/") || fail "/ did not answer 200"
grep -qi '^content-type: text/html' "$tmp/landing.headers" || fail "/ is not text/html"
case "$landing" in *"$public/mcp"*) ;; *) fail "the landing page does not contain $public/mcp" ;; esac
pass "/ serves the landing page with the MCP URL"

for path in /.well-known/oauth-protected-resource/mcp /.well-known/oauth-protected-resource; do
	meta=$(curl -fsS "$base$path") || fail "$path did not answer 200"
	case "$meta" in *"\"resource\":\"$public/mcp\""*) ;; *) fail "$path: resource is not $public/mcp: $meta" ;; esac
	case "$meta" in *"\"authorization_servers\":[\"$OAUTH_ISSUER\"]"*) ;; *) fail "$path: authorization_servers is not [$OAUTH_ISSUER]: $meta" ;; esac
done
pass "both metadata documents name the resource and one authorization server"

status=$(curl -sS -o /dev/null -D "$tmp/401.headers" -w '%{http_code}' -X POST "$base/mcp" \
	-H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
	--data '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}')
[ "$status" = 401 ] || fail "/mcp without a token answered $status, want 401"
grep -qi '^www-authenticate: Bearer resource_metadata=' "$tmp/401.headers" || fail "the 401 has no resource_metadata"
pass "/mcp without a token is 401 with resource_metadata"

tools=$(curl -fsS -X POST "$base/mcp" \
	-H "Authorization: Bearer $token" \
	-H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
	--data '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}') || fail "tools/list failed"
# Every tool carries exactly one inputSchema.
count=$(printf '%s' "$tools" | grep -o '"inputSchema":' | wc -l | tr -d ' ')
[ "$count" = "$expected_tools" ] || fail "tools/list returned $count tools, want $expected_tools (one per snapshot): $tools"
pass "tools/list returns $count tools"

"$bin" user add --subject smoke-user --name Smoke >/dev/null || fail "user add failed"
"$bin" user list | grep -q 'smoke-user' || fail "user list does not show smoke-user"
pass "user add and user list work against the same database"

kill -TERM "$pid"
code=""
for _ in $(seq 1 100); do
	if ! kill -0 "$pid" 2>/dev/null; then
		set +e
		wait "$pid"
		code=$?
		set -e
		break
	fi
	sleep 0.1
done
[ -n "$code" ] || fail "serve did not exit within 10s of SIGTERM"
pid=""
[ "$code" = 0 ] || fail "serve exited $code after SIGTERM, want 0"
grep -q '"msg":"stopped"' "$tmp/serve.log" || fail "no clean stop in the log"
if grep -q "$token" "$tmp/serve.log"; then fail "the log contains the dev token"; fi
pass "SIGTERM exits 0 within 10s"
echo "smoke: all checks passed"
