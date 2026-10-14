# Droplet inventory

Taken read-only on 2026-10-12 over SSH as `aaron` (build plan §4.2), before the wipe. Paths, names and variable **names** only; no values were read or recorded. The wipe is `scripts/wipe-legacy.sh`; its before/after output is summarised at the end.

## Facts for K4

| Fact | Value |
|---|---|
| Host | `165.227.236.140`, DigitalOcean droplet, 1 vCPU, 1.9 GiB RAM, 67 GB disk |
| Architecture | `x86_64` / dpkg `amd64` → build `GOARCH=amd64`, Litestream `litestream-0.5.17-linux-x86_64.deb` (`scripts/provision.sh`) |
| OS | Ubuntu 24.04 LTS (24.04.1 before the baseline, 24.04.5 after), kernel `6.8.0-146-generic` after the reboot |
| systemd | 255 (`systemd-analyze verify` and `security` available) |
| SSH | port 22, `aaron` with key `~/.ssh/spotr`; password and root login disabled by legacy provisioning |
| sudo | `sudo -n true` → `sudo-ok` (`/etc/sudoers.d/aaron`, NOPASSWD) |
| Firewall | `ufw` active, default deny incoming; allows 22, 80, 443 (v4 and v6) |
| DNS | `app.hewn.me A` → `165.227.236.140`; no AAAA; not proxied (DNS-only). `app.spotr.coach` also → the same IP (owner removes, §8.4) |
| Time | `systemd-timesyncd` active, NTP synchronised, zone `Etc/UTC` |
| Swap | `/swapfile`, 1.9 GiB (see *Divergence: fstab* below) |
| Free disk after wipe | 59 GB of 67 GB (8.4 GB used) |
| Listening after wipe | only `sshd` on 22 and `systemd-resolved` on 127.0.0.53/54:53 |

## Host (before)

- `/etc/os-release`: Ubuntu 24.04.1 LTS. `uname -mr`: `6.8.0-36-generic x86_64`.
- `free -h`: 1.9 GiB total, 1.9 GiB swap (211 MiB used). `df -h /`: 67 G, 11 G used.
- `swapon --show`: `/swapfile`, file, 1.9 G.
- `timedatectl`: synchronised, NTP active, UTC.
- `/var/run/reboot-required` present; 122 packages upgradable.

## Network (before)

`sudo ss -ltnp`:

| Address | Process |
|---|---|
| `0.0.0.0:22`, `[::]:22` | sshd |
| `0.0.0.0:80`, `0.0.0.0:443` | dockerd (kamal-proxy) |
| `127.0.0.1:5432` | dockerd (spotr-db) |
| `127.0.0.1:34463` | containerd |
| `127.0.0.53:53`, `127.0.0.54:53` | systemd-resolved |

`sudo ufw status verbose`: active, logging low, default deny incoming / allow outgoing / deny routed; 22, 80, 443 allowed (v4 and v6).

## Services (before)

Running or active units, grouped:

- **Ubuntu cloud image:** apparmor, apport, blk-availability, cloud-init (4 stages), console-setup, cron, dbus, finalrd, getty@tty1, serial-getty@ttyS0, keyboard-setup, kmod-static-nodes, ldconfig, lvm2-monitor, ModemManager, multipathd, plymouth-*, polkit, rsyslog, setvtrgb, snapd.apparmor, snapd.seeded, ssh, sysstat, systemd-* (journald, logind, networkd, resolved, timesyncd, timedated, udevd, …), ubuntu-fan, udisks2, ufw, unattended-upgrades, user@1000.
- **DigitalOcean image:** `do-agent.service`, `droplet-agent.service`, `droplet-agent-update.timer`, `vpc-peering.service` (unit files in `/etc/systemd/system/`), apt lists `digitalocean-agent.list`, `droplet-agent.list`, `/opt/digitalocean`.
- **Legacy provisioning, keep:** `fail2ban.service` (enabled, active).
- **Legacy Hewn:** `docker.service`, `docker.socket`, `containerd.service`.
- **Timers:** apt-daily, apt-daily-upgrade, dpkg-db-backup, droplet-agent-update, e2scrub_all, fstrim, fwupd-refresh, logrotate, man-db, mdcheck_*, mdmonitor-oneshot, motd-news, sysstat-*, systemd-tmpfiles-clean, update-notifier-*. All stock.
- **Cron:** `/etc/cron.d` holds only `.placeholder`, `e2scrub_all`, `sysstat` (stock). `/var/spool/cron/crontabs` is empty.
- `systemctl is-enabled unattended-upgrades` → `enabled`; `/etc/apt/apt.conf.d/20auto-upgrades` present.
- No snaps installed. Only one login user: `aaron` (uid 1000, `/home/aaron`, `/bin/bash`), member of `docker`.

## Docker (before)

`docker ps -a` (name, image, status, ports):

| Container | Image | Status |
|---|---|---|
| `kamal-proxy` | `basecamp/kamal-proxy:v0.9.0` | Up 6 months, `0.0.0.0:80→80`, `0.0.0.0:443→443` |
| `spotr-db` | `postgres:15` | Up 21 months, `127.0.0.1:5432→5432` |
| `hewn-web-93ffb504…` | `aarondthompson/spotr:93ffb504…` | Up 6 months |
| `spotr-web-b93da019…` | `aarondthompson/spotr:b93da019…` | Up 6 months |
| 5 × `hewn-web-<sha>[_uncommitted_…]` | `aarondthompson/spotr:<sha>` | Exited |
| 6 × `spotr-web-<sha>[_replaced_…]` | `aarondthompson/spotr:<sha>` | Exited |

- Images: 11 × `aarondthompson/spotr:*` (incl. `latest`; each ≈160 MB; **each contains the Firebase admin key**), `basecamp/kamal-proxy:v0.9.0` and `:v0.8.4`, `postgres:15`.
- Volumes: `kamal-proxy-config` (TLS certificates for `app.hewn.me` and `app.spotr.coach`).
- Networks: `kamal` (bridge), plus the defaults.
- Mounts (`docker inspect --format '{{json .Mounts}}'`): `kamal-proxy` → volume `kamal-proxy-config`, bind `/home/aaron/.kamal/proxy/apps-config`; `spotr-db` → bind `/home/aaron/spotr-db/data` and `/home/aaron/spotr-db/docker-entrypoint-initdb.d/setup.sql`; app containers have none.
- `/etc/docker/daemon.json` present. Packages: `docker.io 29.1.3`, `containerd 2.2.1`, `runc 1.3.3` (Ubuntu archive).
- Databases in `spotr-db`: `postgres`, `spotr_prod` (owner role `spotr`).

## Files (before)

- `/opt`: `containerd/` (legacy), `digitalocean/` (DO image).
- `/storage`: empty, owned by `aaron` (legacy provisioning, never used).
- `/var/lib`: stock directories plus `docker/` and `containerd/` (legacy).
- `/home/aaron`: `.bash_history`, `.bash_logout`, `.bashrc`, `.profile`, `.cache/`, `.cloud-locale-test.skip`, `.ssh/` (keep); `.docker/` (registry login written by Kamal), `.kamal/`, `spotr-db/` (68 MB; `data/` owned by the container's postgres uid) (legacy).
- `~/.kamal`: `proxy/apps-config/`, `spotr-audit.log`, `hewn-audit.log`, and env files:

  | File | Variable names |
  |---|---|
  | `~/.kamal/apps/spotr/env/accessories/db.env` | `POSTGRES_PASSWORD` |
  | `~/.kamal/apps/spotr/env/roles/web.env` | `AIRTABLE_API_KEY`, `DB_PASSWORD`, `GOOGLE_APPLICATION_CREDENTIALS`, `SPOTR_INTERNAL_API_KEY`, `SPOTR_JWT_SECRET` |
  | `~/.kamal/apps/hewn/env/roles/web.env` | `AIRTABLE_API_KEY`, `DB_PASSWORD`, `GOOGLE_APPLICATION_CREDENTIALS`, `HEWN_INTERNAL_API_KEY`, `HEWN_JWT_SECRET` |

- `~/.docker/config.json`: registry credentials (not read).
- No `/etc/caddy`, `/etc/nginx`, `/etc/litestream.yml` or `/etc/hewn`.

## Attribution

**Base Ubuntu and the DigitalOcean image, keep.** Every stock unit, timer and cron file above; the DigitalOcean agents and their apt lists; `/opt/digitalocean`. From legacy provisioning, kept as base (§4.0): `aaron` with NOPASSWD sudo in `/etc/sudoers.d/aaron`; root and password SSH disabled and the `ClientAlive*` settings in `sshd_config`; `ufw` 22/80/443 default deny; `fail2ban`; `unattended-upgrades` with `20auto-upgrades`; `/swapfile` in `/etc/fstab`; `/etc/sysctl.d/99-security.conf`.

**Legacy Hewn, removed.** `docker.io`, `containerd`, `runc`; `docker.service`, `docker.socket`, `containerd.service`; `/etc/docker/daemon.json`; `/var/lib/docker`, `/var/lib/containerd`, `/opt/containerd`; every container, image, volume and the `kamal` network listed above; `aaron`'s `docker` group membership and the group; `~/.kamal` (env files shredded first); `~/.docker` (shredded); `~/spotr-db` (init script shredded); `/storage`. Packages autoremoved as docker's dependencies: `bridge-utils`, `dns-root-data`, `dnsmasq-base`, `pigz`, `ubuntu-fan`.

**Not legacy Hewn, to be kept.** None. Nothing on the box falls outside the two lists, so the §4.5 stop rule did not trigger.

## Courtesy backup (§4.4)

`~/code/hewn-legacy/archive/` on the laptop (mode 0700, a `*` `.gitignore`, never committed): `spotr-2026-10-12.sql.gz` (`pg_dump -U spotr spotr_prod`, 28 tables, `gunzip -t` clean), `kamal/` (the whole `~/.kamal` tree including the env files), `spotr-db-setup.sql`, `docker-daemon.json`. Files mode 0600.

## Wipe and baseline (2026-10-12)

- `scripts/wipe-legacy.sh`, run once: exit 0; after it, nothing listens on 80, 443 or 5432, `docker` is not installed, every legacy path is absent, `aaron` is in no supplementary groups.
- Baseline (§4.6): `apt-get update && apt-get -y upgrade` (confold; `sshd_config` untouched); `unattended-upgrades` enabled; NTP synchronised; `ufw` re-asserted 22/80/443 and enabled (this added redundant `22/tcp`, `80/tcp`, `443/tcp` rules beside the existing protocol-less ones; harmless, left in place so the SSH rule is never touched); reboot required → rebooted, back in about 25 s on `6.8.0-146-generic`, no reboot pending. One package held back by phasing (`fwupd`), irrelevant on a VM.
- **Divergence: fstab.** Legacy provisioning wrote the swap line as the literal text `\n/swapfile swap swap defaults 0 0\n`, so systemd generated a failing `\x5cn-swapfile.swap` unit and swap did not come back after the reboot (it had been on since January 2025 only because the box had never rebooted). The line was rewritten to `/swapfile swap swap defaults 0 0` (original kept at `/etc/fstab.pre-hewn-2026-10-12`), `swapon -a` run; `swapon --show` lists `/swapfile` and `systemctl --failed` is empty. The swapfile itself was not touched.
