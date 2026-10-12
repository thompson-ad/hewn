# 0011 — Litestream supervises the app in one systemd unit

- **Status:** accepted
- **Date:** 2026-10-03
- **Context:** Litestream's packaged unit runs as root with no hardening. Rev 2.1 ran it as a second unit with a drop-in and had to sequence it after the app, after the database existed, with matching users so the WAL files stayed readable.
- **Decision:** One unit, `hewn.service`, runs `litestream replicate -exec "/opt/hewn/current/hewn serve"` as the `hewn` user. Litestream starts the app as a child, forwards signals, and exits when it exits. The packaged Litestream unit is disabled.
- **Consequences:** One lifecycle, one user, one replicator, no ordering. The app process inherits the two R2 keys in its environment; the hewn user could already read the keys file, so the threat model is unchanged. Restore and `make restore-check` run Litestream directly with the same environment file.
- **Links:** design §10.4, §10.5.
