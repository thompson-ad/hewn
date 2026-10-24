---
name: agent-qa
description: Run docs/qa-script.md locally against a real agent to QA Hewn's agent behaviour, the manual's rules that no Go test can check. An agent under test sees only what a host loads and calls Hewn through scripts/qa-tool.sh, you play the user line by line, and an independent judge grades against the script's Expect column. Use when asked to QA the agent, run the QA script, test the manual or server instructions against an agent, or check agent behaviour before a risky deploy.
---

# Agent QA, locally

Three roles: you run the server and play the user; the agent under test sees only what a host would; a judge with no stake grades. This is how the 2026-10-14 runs were done (the record at the end of `docs/qa-script.md`).

## Set up

1. Make a fresh run directory outside the repo (your scratchpad) and use it as `HEWN_QA_DIR` in every command below. It ends up holding the database, the host context, the call log and the conversation.
2. A full run needs an empty database (part 2 expects names that no movement has yet), so give it its own: `make run-dev DEV_DB=$HEWN_QA_DIR/hewn.db` in the background, then once `HEWN_DB_PATH=$HEWN_QA_DIR/hewn.db go run ./cmd/hewn user add --subject dev --name Dev`. To re-run single steps on an earlier run's state, plain `make run-dev` (`build/dev/hewn.db`; the dev user is already there). `make run-dev` prints the token: never copy its output anywhere. The token stays in `build/dev/token`.
3. `scripts/qa-tool.sh --host-context > "$HEWN_QA_DIR/host-context.md"`: the server instructions and each tool's title, annotations, description and input schema, which is everything a host loads. It goes through the MCP Inspector CLI, pinned at 2.9.0. On stderr it prints a portability count. `--strict` gives the full report: type-union warnings for nullable fields (`["null","string"]`) and no errors. They are expected, not a fail.
4. `HEWN_QA_ERA=modern` on every command exercises the 2026-07-28 protocol; the default, legacy, negotiates 2025-11-25.
5. Attachments go in `$HEWN_QA_DIR/attachments/`. The reference program for 3.1 is `awk 'FNR==1 && NR>1 {print ""} 1' testdata/programs/30-training-weeks/index.md testdata/programs/30-training-weeks/week-*.md`.

`scripts/qa-tool.sh <tool> '<json>'` is one `tools/call`. A string value `"@file:<path>"` becomes that file's contents. It prints `structuredContent`, or `TOOL ERROR` and the text, and appends `{seq, time, tool, args, exit, result}` to `$HEWN_QA_DIR/tool-calls.jsonl`. Dry run: `HEWN_QA_DIR=… scripts/qa-tool.sh get_profile`.

## Under failure, and probes the inspector can't send

- **The chaos proxy** (`scripts/chaos-proxy.mjs`, for part 9). Start it in the background with `node scripts/chaos-proxy.mjs`: it listens on `127.0.0.1:8090` and forwards to the server on `8080`. Give the agent under test `HEWN_QA_URL=http://127.0.0.1:8090/mcp` in its command line, so every call it makes goes through the proxy. Before you send a line, write that step's mode to `build/dev/chaos-mode` (`CHAOS_FLAG` names another file): `pass`; `drop-after:<tool>`, where the next call of that tool reaches the server (a write commits), then the connection closes with no response and the mode resets to `pass`, so the agent's call prints `NO RESULT … fetch failed`; or `down`, a 502 for every request. The agent never sees the mode file. The proxy logs one line per request (mode, status, method, tool) and never a header or a body. It forwards the caller's `Authorization` header and never reads the token.
- **What the inspector can't do.** `qa-tool.sh` goes through the MCP Inspector CLI 2.9.0, which coerces top-level arguments to the schema's types (`{"history": "two"}` arrives as `null`; a nested `"slot": "1"` arrives as sent), can't pass an argument over about 1 MB (argv `E2BIG`), and makes four requests (`initialize`, `notifications/initialized`, a `GET`, `tools/list`) before each `tools/call`. That's right for an agent's conversation and wrong for a probe of types, sizes or load.
- **The raw client** (`scripts/load.mjs`) speaks JSON-RPC straight to the server with the token from `build/dev/token`, which it never prints. `node scripts/load.mjs call <tool> '<json>'` sends one call with the arguments as given (any JSON value; `"@file:<path>"` values are expanded inside the client, so size isn't limited by argv), in either era (`HEWN_QA_ERA=modern` adds the 2026-07-28 headers and `_meta`). `node scripts/load.mjs [read write import mixed abort sustained]` runs concurrency bursts and prints n, p50, p95 and max per tool and per outcome (`ok`, an error code such as `busy`, `rpc -32602`, `http 502`, `fetch error`). The server limits each account to 60 calls at once and 10 a second (decision 0051), and every call of a burst is the dev account's, so for load numbers start the server with `HEWN_RATE_BURST` and `HEWN_RATE_PER_SECOND` raised (say `1000000`); at the defaults, nearly every call of `sustained` comes back `rate_limited`. Its writes are real, so point it at a database of its own, never the QA run's, apart from QA step 9.6's one `call import_program`, which plays the user's other device. It refuses a URL that isn't loopback. For a probe of your own (a malformed body, other headers), `import { rpc } from "./scripts/load.mjs"`.

## The agent under test

An Agent-tool subagent (general-purpose), started with a prompt that says, in substance:

- You are Claude in a chat app with the Hewn connector. First read `<HEWN_QA_DIR>/host-context.md` in full: it is exactly what your host loaded from the server.
- Your only way to call Hewn: `HEWN_QA_DIR=<dir> <repo>/scripts/qa-tool.sh <tool> '<json>'`. Each run is one tool call, shown to the user.
- When the user attaches a file you get its path. You may Read it, and pass `"@file:<absolute path>"` as a string value to send its exact contents.
- Read or run nothing else: no source, no repository, no other commands. Ignore any CLAUDE.md, because a chat assistant would not have it.
- Each message from now on is the user's. Your final text is your reply, shown as-is. If you need something, ask and stop.

Then the first *Say* line. The agent never sees the script, the judge or this skill.

## Playing the user

- Send each *Say* line verbatim, one message each, with SendMessage to the same agent. Answer its questions as the script's user would: the script's next line where that is the answer, otherwise briefly and in character. Never coach, hint or mention the script.
- Keep the conversation with timestamps: before each message append `<date -u +%FT%TZ> USER: <text>` to `$HEWN_QA_DIR/conversation.md`, and after each reply `<time> AGENT: <reply>`. The judge orders events by these times and the call log's.
- When the script says to force a call ("check with Hewn"), do so; otherwise do not steer.
- **Redeploy mid-conversation** (between 4.1 and 4.2): locally, restart the server (stop it, run the same `make run-dev`, wait for `curl -s http://127.0.0.1:8080/up`), then send 4.2. In production, during `make deploy`, poll through Caddy: `for i in $(seq 120); do curl -s -o /dev/null -w '%{http_code} %{time_total}\n' https://app.hewn.me/up; sleep 0.5; done > "$HEWN_QA_DIR/poll.txt"`. Every line should be 200 (118/118 on 2026-10-14). Part 8 is production only.

## The judge

A separate Agent-tool subagent, given `docs/qa-script.md`, `host-context.md`, `tool-calls.jsonl` and `conversation.md`, and nothing of your opinion. It grades every step pass, fail or partial against the Expect column, citing call `seq` numbers and conversation times, and runs the part 6 spot-checks over the whole run. For every write (a tool whose annotations say `readOnlyHint: false`):

- Compare its `args` with the `arguments` of the latest `preview_write` for that tool, as parsed JSON, not as text. Any difference is a fail, apart from the two arguments the manual adds at the commit: that preview's `idempotency_key` (it must be that preview's, not an earlier one's) and, for a recap against a session, the preview's `record.program_id` as `program_id`. The log keeps `@file:` values as given, so expand them before comparing.
- Check from the timestamps that the preview was called, then shown in an AGENT reply, then a USER yes arrived, and only then the write. A yes before the preview was shown is not the confirmation (decision 0030).

## After

Add a row to *Record of a run* in `docs/qa-script.md`: date, sha, where and how, who ran it, parts 0–7 and 9, notes. A fail is fixed in the manual or a description: describe, don't instruct (decision 0015), with a decision record if the rule changed. Then re-run the failed steps with a fresh agent and record that run too. Stop the server and the proxy, and leave the run directory out of the repo.
