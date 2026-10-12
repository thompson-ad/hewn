# 0020 — Operations as built for the skeleton

- **Status:** accepted
- **Date:** 2026-10-12
- **Context:** K4 turned design §10.4–§10.7 into files. A few details were left open by the design or differed from the brief.
- **Decision:**
  - **Landing page.** `landing.html` is embedded and rendered once at startup with one value, the MCP URL (`HEWN_PUBLIC_URL` + `/mcp`), through `html/template`; the bytes are then static, scriptless and cached for an hour. Only `GET /` serves it (`/{$}`); every other unknown path is 404.
  - **Litestream package.** The release asset for amd64 is named `litestream-0.5.17-linux-x86_64.deb` (not `…-amd64.deb`); its SHA-256 `a191a0928884d1820fab1f866ede1d0d5811c323d0587bf863a43481a82a7668` is from the release's `checksums.txt` and matched a local download.
  - **Placeholders.** `provision.sh` refuses a `<…>` placeholder on any non-comment line of `deploy/hewn.env` or `deploy/litestream.yml`; comments may name them.
  - **Switching.** `scripts/remote.sh switch <sha>` is the one place that points `current` at a release, restarts and health-checks by sha; `deploy.sh` calls it after uploading and `make rollback` calls it directly (a unique sha prefix is accepted). `deploy.sh` also refuses a binary whose Go stamp is not exactly the clean `HEAD`.
  - **Caddy upgrades.** Caddy's apt origin is added to unattended-upgrades as `site=dl.cloudsmith.io`, the host its repository is served from.
  - **Smoke.** `make smoke` lets `serve` pick a free port (`HEWN_ADDR=127.0.0.1:0`) and reads it from the `listening` log line; the public URL it checks for is nominal.
- **Consequences:** The landing page always names the server's real MCP URL, including under `make run-dev` and in tests. Deploy and rollback share one tested code path.
- **Links:** design §10.2, §10.4, §10.5, §10.7; decision 0014; `docs/runbook.md`.
