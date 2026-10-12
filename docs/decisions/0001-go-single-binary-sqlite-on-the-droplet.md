# 0001 — One Go binary with SQLite on the existing droplet; no containers, no platform

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** One user for the foreseeable future, an existing DigitalOcean droplet already paid for, and a goal of a stack that is simple, current and cheap to maintain. Legacy Hewn ran Go + Postgres in Docker via Kamal with its own OAuth server and a React frontend; most of that complexity served nobody.
- **Decision:** A single static Go binary (`go 1.27.1`, `modernc.org/sqlite`, the official MCP go-sdk) run by systemd on the droplet, Caddy in front for HTTPS, SQLite in WAL mode on local disk. No Docker anywhere. Deploys are a short script that uploads a binary and switches a symlink.
- **Consequences:** One process owns the database, which makes transactions and backups simple. Scaling out is not a goal and would need a different store; the roadmap accepts this. Kamal, Dokku, Coolify, Fly and Cloudflare Workers were considered; the first four added parts for no benefit at this scale, and Workers would have meant a TypeScript rewrite of a Go design the owner wanted to keep.
- **Links:** design §1, §2, §10; rev 2.1 §13 for the platform comparison.
