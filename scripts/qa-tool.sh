#!/usr/bin/env bash
# Call Hewn on the local dev server the way a host would, for agent QA
# (`.claude/skills/agent-qa`, docs/qa-script.md, runbook *Local agent QA*).
#
#   scripts/qa-tool.sh <tool> ['<json arguments>']
#   scripts/qa-tool.sh --host-context [--strict]
#
# Goes through the MCP Inspector CLI, version pinned, to `make run-dev` with
# the token in build/dev/token, which it never prints or writes.
#
# A tool call: a string value "@file:<path>" anywhere in the arguments is
# replaced by that file's contents. Prints the tool's structuredContent, or
# `TOOL ERROR` and the error text when the result has isError (exit 1); exit 2
# when there is no result at all. Appends one JSON line per call (seq, time,
# tool, args as given, exit, result capped at 30000 characters) to
# $HEWN_QA_DIR/tool-calls.jsonl.
#
# --host-context prints, as markdown, what a host loads on connecting: the
# server's instructions and every tool's title, annotations, description and
# input schema. --strict asks the inspector for its full schema portability
# report on stderr.
#
# Environment: HEWN_QA_DIR (tool calls: the run's directory), HEWN_QA_URL
# (default http://127.0.0.1:8080/mcp), HEWN_QA_ERA (legacy, auto or modern;
# default legacy).
set -euo pipefail

INSPECTOR=@modelcontextprotocol/inspector@2.9.0
url=${HEWN_QA_URL:-http://127.0.0.1:8080/mcp}
root=$(cd "$(dirname "$0")/.." && pwd)

if [ $# -lt 1 ]; then
	echo "usage: scripts/qa-tool.sh <tool> ['<json arguments>'] | --host-context [--strict]" >&2
	exit 2
fi
if [ ! -s "$root/build/dev/token" ]; then
	echo "qa-tool: no build/dev/token; run make run-dev" >&2
	exit 2
fi
token=$(cat "$root/build/dev/token")

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# inspect <out> <inspector args...>: one inspector call, its JSON in $tmp/<out>
# and its stderr in $tmp/err.
inspect() {
	local out=$1
	shift
	npx -y "$INSPECTOR" --cli "$url" --transport http --protocol-era "${HEWN_QA_ERA:-legacy}" \
		--header "Authorization: Bearer $token" --stored-auth-only --format json "$@" >"$tmp/$out" 2>"$tmp/err"
}

# The inspector's stderr, with the token masked in case it ever echoes it.
inspector_err() {
	local e
	e=$(cat "$tmp/err")
	if [ -n "$e" ]; then printf '%s\n' "${e//"$token"/<token>}"; fi
}

if [ "$1" = --host-context ]; then
	shift
	inspect init.json --method initialize || { inspector_err >&2; exit 2; }
	inspect tools.json --method tools/list "$@" || { inspector_err >&2; exit 2; }
	inspector_err >&2
	# JavaScript, not shell: the backticks are a markdown fence.
	# shellcheck disable=SC2016
	node -e '
const fs = require("fs");
const init = JSON.parse(fs.readFileSync(process.argv[1], "utf8")).result;
const tools = JSON.parse(fs.readFileSync(process.argv[2], "utf8")).result.tools;
const out = ["# What your host loaded from the Hewn MCP server", "", "## Server instructions", "",
	init.instructions.trim(), "", "## Tools (" + tools.length + ")", ""];
for (const t of tools) {
	out.push("### " + t.name + " — " + t.title, "Annotations: " + JSON.stringify(t.annotations), "",
		t.description, "", "Input schema:", "```json", JSON.stringify(t.inputSchema), "```", "");
}
process.stdout.write(out.join("\n"));' "$tmp/init.json" "$tmp/tools.json"
	exit
fi

tool=$1
given=${2:-"{}"}
if [ -z "${HEWN_QA_DIR:-}" ]; then
	echo "qa-tool: set HEWN_QA_DIR to the run's directory" >&2
	exit 2
fi
mkdir -p "$HEWN_QA_DIR"

args=$(node -e '
const fs = require("fs");
const expand = (v) => typeof v === "string" && v.startsWith("@file:") ? fs.readFileSync(v.slice(6), "utf8")
	: Array.isArray(v) ? v.map(expand)
	: v && typeof v === "object" ? Object.fromEntries(Object.entries(v).map(([k, w]) => [k, expand(w)]))
	: v;
try {
	const a = JSON.parse(process.argv[1]);
	if (!a || typeof a !== "object" || Array.isArray(a)) throw new Error("the arguments are not a JSON object");
	process.stdout.write(JSON.stringify(expand(a)));
} catch (e) {
	console.error("qa-tool: " + e.message);
	process.exit(2);
}' "$given")

called_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
code=0
inspect call.json --method tools/call --tool-name "$tool" --tool-args-json "$args" || code=$?
inspector_err >"$tmp/err.masked"

node -e '
const fs = require("fs");
const [file, errFile, log, tool, given, time, code] = process.argv.slice(1);
const raw = fs.readFileSync(file, "utf8");
let r = null;
try { r = JSON.parse(raw).result || null; } catch {}
let shown, exit;
if (!r) {
	const err = fs.readFileSync(errFile, "utf8").trim().split("\n").slice(-5).join("\n");
	shown = "NO RESULT (inspector exit " + code + "): " + (err || raw.slice(0, 500));
	exit = 2;
} else if (r.isError) {
	shown = "TOOL ERROR\n" + (r.content || []).map((c) => c.text || "").join("\n");
	exit = 1;
} else {
	shown = JSON.stringify(r.structuredContent ?? r.content, null, 1);
	exit = 0;
}
let args;
try { args = JSON.parse(given); } catch { args = given; }
const seq = fs.existsSync(log) ? fs.readFileSync(log, "utf8").split("\n").filter(Boolean).length + 1 : 1;
const result = shown.length > 30000 ? shown.slice(0, 30000) + " …[truncated]" : shown;
fs.appendFileSync(log, JSON.stringify({ seq, time, tool, args, exit, result }) + "\n");
console.log(shown);
process.exit(exit);' "$tmp/call.json" "$tmp/err.masked" "$HEWN_QA_DIR/tool-calls.jsonl" "$tool" "$given" "$called_at" "$code"
