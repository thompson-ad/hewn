#!/usr/bin/env bash
# Provision the droplet for Hewn (design §10.4; `make provision`; orchestrator only).
#
# Run once to set a server up; safe to re-run to push changed config. Runs on the
# laptop and drives the host over SSH as aaron (passwordless sudo). Short and
# linear: no change detection, no dry run. It does not start hewn; the first
# `make deploy` does. It leaves the firewall, SSH and every other account alone.
#
# Secrets: the only ones are the two R2 keys in ~/.config/hewn/litestream.env.
# That file is streamed over SSH stdin into `install` on the host and is never
# printed, echoed or put on a command line.
set -euo pipefail

HOST=${HOST:-165.227.236.140}
SSH_KEY=${SSH_KEY:-$HOME/.ssh/spotr}
SECRETS=${HEWN_LITESTREAM_ENV:-$HOME/.config/hewn/litestream.env}

# Litestream 0.5.17 for the droplet's architecture (docs/droplet-inventory.md:
# x86_64 / dpkg amd64). The SHA-256 is copied from the release's checksums.txt
# and was confirmed by downloading the asset and hashing it.
LITESTREAM_VERSION=0.5.17
LITESTREAM_DEB=litestream-${LITESTREAM_VERSION}-linux-x86_64.deb
LITESTREAM_SHA256=a191a0928884d1820fab1f866ede1d0d5811c323d0587bf863a43481a82a7668

cd "$(dirname "$0")/.."

die() { printf 'provision: %s\n' "$*" >&2; exit 1; }
remote() { ssh -o BatchMode=yes -i "$SSH_KEY" "aaron@$HOST" "$@"; }

# 1. Refuse placeholders. Comment lines may mention them; values may not.
for f in deploy/hewn.env deploy/litestream.yml; do
	if grep -v '^[[:space:]]*#' "$f" | grep -Eq '<[^>]+>'; then
		die "$f still contains a <…> placeholder; fill it in first (build plan §8.1)"
	fi
done

# The secrets file must exist with both keys. Only the variable names are checked.
[ -s "$SECRETS" ] || die "$SECRETS is missing or empty"
grep -q '^LITESTREAM_ACCESS_KEY_ID=.' "$SECRETS" || die "$SECRETS has no LITESTREAM_ACCESS_KEY_ID"
grep -q '^LITESTREAM_SECRET_ACCESS_KEY=.' "$SECRETS" || die "$SECRETS has no LITESTREAM_SECRET_ACCESS_KEY"

echo "== checking the host"
remote true || die "cannot reach aaron@$HOST with $SSH_KEY (is the key in ssh-agent?)"

# 2. Refuse if anything but Caddy listens on 80 or 443.
others=$(remote "sudo ss -ltnpH '( sport = :80 or sport = :443 )'" | grep -v '"caddy"' || true)
if [ -n "$others" ]; then
	printf '%s\n' "$others" >&2
	die "something other than Caddy is listening on 80 or 443"
fi

# 3–5. Packages, Caddy, the hewn user and directories, Litestream.
echo "== packages, caddy, hewn user, litestream"
remote "sudo bash -s -- '$LITESTREAM_VERSION' '$LITESTREAM_DEB' '$LITESTREAM_SHA256'" <<'REMOTE'
set -euo pipefail
version=$1 deb=$2 sha=$3
export DEBIAN_FRONTEND=noninteractive

apt-get update -q
apt-get install -y -q sqlite3 curl gnupg debian-keyring debian-archive-keyring apt-transport-https

if [ ! -f /etc/apt/sources.list.d/caddy-stable.list ]; then
	curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/gpg.key \
		| gpg --batch --yes --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
	curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt \
		> /etc/apt/sources.list.d/caddy-stable.list
	chmod 0644 /usr/share/keyrings/caddy-stable-archive-keyring.gpg /etc/apt/sources.list.d/caddy-stable.list
	apt-get update -q
fi
apt-get install -y -q caddy
# Let unattended-upgrades apply Caddy's releases (design §10.4).
cat > /etc/apt/apt.conf.d/52hewn-caddy-upgrades <<'APT'
Unattended-Upgrade::Origins-Pattern { "site=dl.cloudsmith.io"; };
APT

id hewn >/dev/null 2>&1 || useradd --system --home-dir /var/lib/hewn --no-create-home --shell /usr/sbin/nologin hewn
install -d -o root -g root -m 0755 /opt/hewn /opt/hewn/releases
install -d -o root -g root -m 0755 /etc/hewn
install -d -o hewn -g hewn -m 0700 /var/lib/hewn

if [ "$(dpkg-query -W -f='${Version}' litestream 2>/dev/null || true)" != "$version" ]; then
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	curl -fsSL -o "$tmp/$deb" "https://github.com/benbjohnson/litestream/releases/download/v$version/$deb"
	echo "$sha  $tmp/$deb" | sha256sum -c -
	dpkg -i "$tmp/$deb"
fi
# hewn.service is the only replicator; the packaged unit stays off.
systemctl disable --now litestream.service 2>/dev/null || true
REMOTE

# 6. Configuration from deploy/, each streamed over stdin into install.
echo "== configuration"
put() { # put <local file> <remote path> <mode>
	remote "sudo install -o root -g root -m $3 /dev/stdin $2" < "$1"
}
put deploy/litestream.yml /etc/litestream.yml 0644
put deploy/Caddyfile /etc/caddy/Caddyfile 0644
put deploy/hewn.env /etc/hewn/hewn.env 0640
put deploy/hewn.service /etc/systemd/system/hewn.service 0644

# 7. The secrets file: stdin only, mode 0600, never echoed.
put "$SECRETS" /etc/hewn/litestream.env 0600

# 8. Validate on the host, then load. hewn is enabled but not started.
echo "== validating"
remote "sudo bash -s" <<'REMOTE'
set -euo pipefail
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemd-analyze verify /etc/systemd/system/hewn.service
systemctl daemon-reload
systemctl enable --now caddy
systemctl reload caddy
systemctl enable hewn
echo "provisioned; the first make deploy starts hewn"
REMOTE

echo "== done. Next: make deploy, then on the host: systemd-analyze security hewn.service (record the score in docs/runbook.md)"
