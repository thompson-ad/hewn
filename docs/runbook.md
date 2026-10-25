# Hewn — runbook

How to run Hewn in production and locally. The design behind it is `docs/system-design.md` §10.

**Where:** DigitalOcean droplet `165.227.236.140` (Ubuntu 24.04, amd64), `app.hewn.me`. SSH as `aaron` with `~/.ssh/spotr`, which is passphrase-protected and must be in ssh-agent (`ssh-add --apple-use-keychain ~/.ssh/spotr`). Every script uses `-o BatchMode=yes`, so a missing key fails at once instead of prompting. The Makefile's `HOST` and `SSH_KEY` hold the address and key.

**What runs:** one systemd unit, `hewn.service`, in which Litestream (`/usr/bin/litestream replicate -exec …`) supervises `/opt/hewn/current/hewn serve` and streams `/var/lib/hewn/hewn.db` to the R2 bucket `hewn-backups`. Caddy terminates HTTPS and proxies to `127.0.0.1:8080`.

| Path on the host | Contents |
|---|---|
| `/opt/hewn/releases/<sha>/hewn` | one root-owned binary per deployed commit |
| `/opt/hewn/current` | symlink to the live release |
| `/var/lib/hewn/` | `hewn.db` and its WAL, `snapshots/` (pre-migration copies, newest 5), Litestream's state |
| `/etc/hewn/hewn.env` | non-secret config, from `deploy/hewn.env` |
| `/etc/hewn/litestream.env` | the two R2 keys (0600), from `~/.config/hewn/litestream.env` on the laptop |
| `/etc/litestream.yml`, `/etc/caddy/Caddyfile`, `/etc/systemd/system/hewn.service` | from `deploy/` |

**The host:** Ubuntu 24.04 LTS on amd64 (1 vCPU, 1.9 GiB RAM, 67 GB disk), systemd 255. `aaron` has passwordless sudo (`/etc/sudoers.d/aaron`); root and password SSH are off. `ufw` denies incoming except 22, 80 and 443 (each listed twice, with and without `/tcp`: harmless, and the SSH rule is never touched). `fail2ban` and `unattended-upgrades` run, the latter including Caddy's apt origin (`site=dl.cloudsmith.io`). Swap is a 2 GB `/swapfile`; its `/etc/fstab` line was repaired on 2026-10-12 (the original, with a literal `\n` that stopped swap coming back after a reboot, is `/etc/fstab.pre-hewn-2026-10-12`). The box ran legacy Hewn (Docker, Kamal, Postgres) until it was wiped on 2026-10-12; the inventory and the wipe script are in git at `v0.1.0` (`git show v0.1.0:docs/droplet-inventory.md`).

## Provision (once)

Prerequisites: `deploy/hewn.env` has the real `OAUTH_ISSUER` and `deploy/litestream.yml` the real R2 account id, committed; `~/.config/hewn/litestream.env` holds `LITESTREAM_ACCESS_KEY_ID=…` and `LITESTREAM_SECRET_ACCESS_KEY=…` (mode 0600; never print it).

```
make provision
```

It refuses while a `<…>` placeholder remains or anything but Caddy listens on 80/443; installs `sqlite3`, `curl` and Caddy (adding Caddy's apt origin to unattended-upgrades); creates the `hewn` system user and the directories; installs Litestream 0.5.17 from `litestream-0.5.17-linux-x86_64.deb`, checksum-verified, and disables the packaged `litestream.service`; installs the config files and streams the secrets file over stdin; validates the Caddyfile and the unit on the host; enables Caddy and `hewn`. It does not start `hewn`: the first deploy does. Re-running it pushes changed config.

After the first deploy, record the unit's exposure score here:

```
ssh -i ~/.ssh/spotr aaron@165.227.236.140 'systemd-analyze security hewn.service | tail -1'
```

Security score: **3.3 OK** (`systemd-analyze security hewn.service`, systemd 255, provisioned 2026-10-12).

## Deploy

```
make deploy
```

From a clean, committed tree only. It builds the static linux/amd64 binary stamped with the commit, uploads it to `/opt/hewn/releases/<sha>/`, switches `current` atomically, restarts `hewn` (which snapshots and migrates before it listens) and waits up to 30 s for `/up` to answer `ok <sha>`. Caddy holds requests for up to 15 s while `hewn` restarts, so clients see a pause, not an error. On success it keeps the newest five releases.

On a failed health check it prints the last 50 journal lines and the exact rollback command, and exits non-zero.

## Roll back

```
make rollback SHA=<sha>
```

Points `current` at that release (a unique prefix is enough), restarts and health-checks it. A migration that already ran stays applied: migrations are additive, so the older binary starts against the newer schema (it logs a warning and carries on).

## Connect and enable a user

Hewn is invite-only. Connecting takes two people: the new user signs in from their assistant, then you add their AuthKit id to the allowlist. Nobody reconnects afterwards.

**AuthKit, once (WorkOS dashboard).** Sign-in depends on these settings. Change them only if sign-in breaks.

- The issuer is `https://loving-bud-20.authkit.app`, with no trailing slash. It must equal `OAUTH_ISSUER` in `deploy/hewn.env`.
- Under *Connect → Configuration*, **Client ID Metadata Document** and **Dynamic Client Registration** are both on. Claude uses the first; clients that can't use it fall back to the second.
- The Resource Indicator `https://app.hewn.me/mcp` is added and set as the **default**, so tokens carry that audience. Hewn rejects any other audience.
- Sign-ups are restricted, if the dashboard allows. Anyone who can sign in only reaches "not enabled", but there's no reason to collect accounts.

Check from anywhere:

```
curl -s https://app.hewn.me/.well-known/oauth-protected-resource/mcp
# {"resource":"https://app.hewn.me/mcp","authorization_servers":["https://loving-bud-20.authkit.app"],…}
curl -s https://loving-bud-20.authkit.app/.well-known/oauth-authorization-server
# must include "client_id_metadata_document_supported":true and a "registration_endpoint"
```

**What the user does.** The page at `https://app.hewn.me/` walks them through it.

1. In Claude (web, desktop or mobile), open *Settings → Connectors → Add custom connector*.
2. Enter the name `Hewn` and the URL `https://app.hewn.me/mcp`.
3. Keep the two options Claude marks *Detected*: **Sign in now** for authentication, and **Use Claude's published identity** for the OAuth client. Leave request headers empty. If sign-in later fails at the AuthKit step, the fallback is *Register automatically* for the OAuth client.
4. Choose *Connect* and sign in, or create an account, on AuthKit's page.
5. Turn Hewn on in a chat and ask anything, for example "What's my Hewn profile?". The first answer is:

   ```
   forbidden: this account isn't enabled on this server (subject user_01…). Next: the user sends this id to the person who invited them; once it is enabled, the same request works, with nothing to reconnect
   ```

ChatGPT should work the same way: developer mode, then a connector with OAuth (steps on the landing page). Only Claude has been tested.

**What you do.**

1. Get their subject, the `user_01…` id. The simplest way is to ask them for it: it's in the answer above. Or find it in the journal. The warning is logged at most once an hour per subject, so search the recent journal rather than following it:

   ```
   ssh -o BatchMode=yes -i ~/.ssh/spotr aaron@165.227.236.140 \
     'sudo journalctl -u hewn --since "-1 day" -o cat | grep "unknown subject"'
   # {"time":"…","level":"WARN","msg":"unknown subject user_01…","subject":"user_01…",…}
   ```

   `make logs` shows only new lines. It works if you're watching while they ask.
2. Enable them. `NAME` is a display name for `user list`.

   ```
   make user-add SUBJECT=user_01… NAME=Sam
   # enabled Sam (subject user_01…) as usr_…
   scripts/remote.sh users        # ID, SUBJECT, NAME, CREATED for every enabled user
   ```

3. Tell them to ask again. It works at once: the allowlist is read on every request, so there's no restart and no reconnect.

Each AuthKit account is its own subject. A second account, or a teammate, needs its own `user-add`.

**Disable a user.** This only works for an account with no training data. It refuses otherwise, because history is never deleted from the CLI (decision 0017).

```
ssh -o BatchMode=yes -i ~/.ssh/spotr aaron@165.227.236.140 'sudo -u hewn /opt/hewn/current/hewn user remove --subject user_01…'
```

**When connecting goes wrong**

| What they see | Likely cause | Check or fix |
|---|---|---|
| Claude can't add or reach the connector | Hewn or Caddy is down, or the URL is wrong | `curl -s https://app.hewn.me/up` answers `ok <sha>`. The URL ends in `/mcp`. |
| An error on AuthKit's page before or after signing in | The WorkOS settings above: CIMD or DCR off, or the Resource Indicator missing | Fix it in the dashboard, then have them press *Connect* again. As a stopgap, *Register automatically* for the OAuth client. |
| Signed in, but Claude keeps asking them to reconnect, and the journal shows `"status":401` on `/mcp` | The token's issuer or audience doesn't match: `OAUTH_ISSUER` differs from the AuthKit domain, or the Resource Indicator isn't the default | Compare `/etc/hewn/hewn.env` with the issuer above, and the Resource Indicator with `https://app.hewn.me/mcp`. |
| `forbidden: this account isn't enabled … (subject user_…)` | Not on the allowlist yet | Steps 1–3 above. |
| No `unknown subject` line to find | It's logged once an hour per subject, or they haven't asked anything yet | Search the last day as above, or ask them for the id. |

## Host confirmations (off)

A write can ask the host to confirm it before it commits, for a host that speaks 2026-07-28 and can show a form (decision 0057). It is off, and `deploy/hewn.env` leaves it off. Turning it on is the owner's call, once a host the owner uses supports multi-round trips: add `HEWN_CONFIRM_WITH_HOST=1` to `/etc/hewn/hewn.env`, `sudo systemctl restart hewn`, and check that the journal's `listening` line says `"confirm_with_host":true`. Every other client writes as before. A user who says no in the host gets `declined`, which the request log codes as such; a confirmation takes two request lines, one for the question and one for the answer.

## Logs

```
make logs        # journalctl -u hewn -f -o cat, over SSH
```

One JSON line per request: method, path, status, duration, user id, tool, error code, request id. An `internal` error quoted by an agent carries a request id; search the journal for it to find the stack. `busy` (a write waited 5 s for the writer) and `rate_limited` (an account over 10 calls a second) are load, not faults, and `cancelled` is a client that gave up: none of them is an ERROR line (decisions 0050, 0051). Tokens, `Authorization` headers, profile bodies and notes are never logged.

## Backups and restore

Litestream replicates continuously to `s3://hewn-backups/hewn` on Cloudflare R2. Exactly one replicator runs: the `hewn.service` process. Litestream adds `_litestream_seq` and `_litestream_lock` tables; ignore them in row counts.

**Check a restore** without touching the live database:

```
make restore-check
```

It restores the latest replica to `/var/lib/hewn/restore-check.db`, runs `PRAGMA integrity_check`, prints per-table row counts next to the live database's (excluding `_litestream_*`), and deletes the copy. Run it once at go-live and whenever you want reassurance.

**Restore for real** (on the host):

```
sudo systemctl stop hewn
# /var/lib/hewn is 0700 hewn:hewn, so every step runs under sudo with absolute paths (no cd)
# a fresh aside directory per restore, so a second restore never overwrites the first one's files
aside=/var/lib/hewn/aside-$(date -u +%Y%m%dT%H%M%SZ)
sudo mkdir "$aside"
sudo sh -c 'for f in hewn.db hewn.db-wal hewn.db-shm .hewn.db-litestream; do [ -e "/var/lib/hewn/$f" ] && mv "/var/lib/hewn/$f" "$1"/; done; true' sh "$aside"
sudo ls -A /var/lib/hewn   # hewn.db must not be listed before you restore
sudo systemd-run --wait --pty --uid=hewn --gid=hewn -p EnvironmentFile=/etc/hewn/litestream.env \
  /usr/bin/litestream restore -config /etc/litestream.yml /var/lib/hewn/hewn.db
# point in time: add -timestamp 2026-10-12T06:00:00Z before the path
sudo -u hewn sqlite3 /var/lib/hewn/hewn.db 'PRAGMA integrity_check'
sudo systemctl start hewn
```

Pre-migration snapshots (`/var/lib/hewn/snapshots/pre-migrate-<from>-to-<to>-<UTC>.db`) are a second, local way back from a bad migration: stop `hewn`, move the live files into a new aside directory as above, `sudo -u hewn cp /var/lib/hewn/snapshots/<snapshot>.db /var/lib/hewn/hewn.db`, start the previous release with `make rollback`.

## Local agent QA

```
make run-dev
```

Starts `hewn serve` on `127.0.0.1:8080` with `HEWN_ENV=development`, a database in `build/dev/` and a dev token (printed; kept in `build/dev/token`). Enable the dev user once, in another terminal:

```
HEWN_DB_PATH=build/dev/hewn.db go run ./cmd/hewn user add --subject dev --name Dev
```

Add it to Claude Code as an HTTP MCP server:

```
claude mcp add --transport http hewn-dev http://127.0.0.1:8080/mcp --header "Authorization: Bearer $(cat build/dev/token)"
```

Then run `docs/qa-script.md` against it before a risky deploy. The dev token works only when `HEWN_ENV=development`; `serve` refuses to start with a dev token in production.

To run the script with an agent under test and an independent judge instead of by hand, follow the `agent-qa` skill (`.claude/skills/agent-qa/SKILL.md`). It calls the server through `scripts/qa-tool.sh`, which reads the token from `build/dev/token` and never prints it. Part 9 of the script runs the agent behind `scripts/chaos-proxy.mjs`, which can drop a committed write's response. `scripts/load.mjs` sends raw JSON-RPC calls and load bursts to a scratch database; the skill says when to use it.

## Smoke test

```
make smoke
```

Builds the binary for this machine and checks it end to end on a free loopback port: `/up`, the landing page, both metadata documents, the 401, `tools/list` (one tool per snapshot file: 16 in step 1), `user add` and `user list`, and a clean exit on SIGTERM. CI runs it on every push.

## Agent QA in production

Run `docs/qa-script.md` in Claude against `https://app.hewn.me/mcp`, with someone running `make deploy` once mid-conversation (part 4) to prove a redeploy is a pause, not an error. Every write in it is real; its part 8 says how to clean up. Record the run in the table at its end.

## Freezing the tool contracts (at a tag)

From a clean `main` that is deployed and green:

```
v=v0.2.0          # the version being tagged
make baseline     # copies internal/mcpserver/testdata/tools/ to testdata/tools-baseline/
git add internal/mcpserver/testdata/tools-baseline
git commit -m "release: $v contract baseline"
git tag "$v"
git push origin main "$v"
```

From then on `TestToolContractsCompatible` fails any change that removes a tool or a field, retypes a field, removes an enum value or makes an input required (roadmap §3 rule 2; decision 0027). Run it at each tag, never to make a failing change pass: a contract that must change shape gets a new tool name.
