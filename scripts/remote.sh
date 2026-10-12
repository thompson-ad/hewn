#!/usr/bin/env bash
# Operations on the droplet over SSH (design §10.4, §10.5; docs/runbook.md).
#
#   scripts/remote.sh switch <sha>          point current at a release, restart, health-check by sha
#   scripts/remote.sh rollback <sha>        the same, for `make rollback SHA=<sha>` (a unique prefix is enough)
#   scripts/remote.sh prune                 keep the newest five releases (never the current one)
#   scripts/remote.sh user-add <sub> <name> enable an AuthKit subject (orchestrator only)
#   scripts/remote.sh users                 list enabled users
#   scripts/remote.sh logs                  follow the hewn journal
#   scripts/remote.sh restore-check         restore the latest replica aside and compare row counts
#
# Every SSH call uses BatchMode, so a key missing from ssh-agent fails fast.
set -euo pipefail

HOST=${HOST:-165.227.236.140}
SSH_KEY=${SSH_KEY:-$HOME/.ssh/spotr}

die() { printf 'remote: %s\n' "$*" >&2; exit 2; }
remote() { ssh -o BatchMode=yes -i "$SSH_KEY" "aaron@$HOST" "$@"; }

switch() {
	local sha=$1
	case "$sha" in *[!0-9a-f]* | "") die "not a commit sha: $sha" ;; esac
	remote "sudo bash -s -- $sha" <<'REMOTE'
set -euo pipefail
want=$1
matches=$(find /opt/hewn/releases -mindepth 1 -maxdepth 1 -type d -name "$want*" | sort)
if [ "$(printf '%s\n' "$matches" | grep -c .)" != 1 ]; then
	echo "no single release matches $want; releases on the host:" >&2
	ls -1t /opt/hewn/releases >&2
	exit 3
fi
rel=$matches
sha=$(basename "$rel")
[ -x "$rel/hewn" ] || { echo "$rel/hewn is missing" >&2; exit 3; }
prev=$(basename "$(readlink /opt/hewn/current 2>/dev/null || echo none)")

ln -sfn "$rel" /opt/hewn/current.new
mv -T /opt/hewn/current.new /opt/hewn/current
echo "current: $sha (was $prev); restarting hewn"
systemctl restart hewn

for _ in $(seq 1 60); do
	if [ "$(curl -fsS --max-time 2 http://127.0.0.1:8080/up 2>/dev/null)" = "ok $sha" ]; then
		echo "healthy: /up answers ok $sha"
		exit 0
	fi
	sleep 0.5
done
echo "health check failed: /up did not answer ok $sha within 30s; the last 50 journal lines:" >&2
journalctl -u hewn -n 50 --no-pager >&2 || true
echo "" >&2
echo "roll back with:  make rollback SHA=$prev" >&2
exit 1
REMOTE
}

prune() {
	remote "sudo bash -s" <<'REMOTE'
set -euo pipefail
cur=$(readlink -f /opt/hewn/current)
ls -1dt /opt/hewn/releases/*/ | tail -n +6 | while read -r d; do
	d=${d%/}
	if [ "$d" != "$cur" ]; then
		rm -rf -- "$d"
		echo "pruned $(basename "$d")"
	fi
done
REMOTE
}

restore_check() {
	remote "sudo bash -s" <<'REMOTE'
set -euo pipefail
live=/var/lib/hewn/hewn.db
out=/var/lib/hewn/restore-check.db
cleanup() { rm -f "$out" "$out-wal" "$out-shm"; }
cleanup
trap cleanup EXIT
systemd-run --wait --pipe --quiet --uid=hewn --gid=hewn -p EnvironmentFile=/etc/hewn/litestream.env \
	/usr/bin/litestream restore -config /etc/litestream.yml -o "$out" "$live"
echo "integrity_check: $(sudo -u hewn sqlite3 -readonly "$out" 'PRAGMA integrity_check')"
printf '%-24s %10s %10s\n' table live restored
tables=$(sudo -u hewn sqlite3 -readonly "$live" \
	"SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT GLOB 'sqlite_*' AND name NOT GLOB '_litestream_*' ORDER BY name")
status=0
for t in $tables; do
	l=$(sudo -u hewn sqlite3 -readonly "$live" "SELECT count(*) FROM \"$t\"")
	r=$(sudo -u hewn sqlite3 -readonly "$out" "SELECT count(*) FROM \"$t\"" 2>/dev/null || echo missing)
	mark=""
	if [ "$l" != "$r" ]; then mark="  <- differs"; status=1; fi
	printf '%-24s %10s %10s%s\n' "$t" "$l" "$r" "$mark"
done
exit $status
REMOTE
}

cmd=${1:-}
[ $# -gt 0 ] && shift
case "$cmd" in
switch | rollback)
	[ $# -eq 1 ] || die "usage: $0 $cmd <sha>"
	switch "$1"
	;;
prune)
	prune
	;;
user-add)
	[ $# -eq 2 ] || die "usage: $0 user-add <subject> <name>"
	remote "sudo -u hewn /opt/hewn/current/hewn user add --subject $(printf %q "$1") --name $(printf %q "$2")"
	;;
users)
	remote "sudo -u hewn /opt/hewn/current/hewn user list"
	;;
logs)
	remote "sudo journalctl -u hewn -f -o cat"
	;;
restore-check)
	restore_check
	;;
*)
	die "usage: $0 switch|rollback <sha> | prune | user-add <subject> <name> | users | logs | restore-check"
	;;
esac
