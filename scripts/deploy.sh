#!/usr/bin/env bash
# Deploy the current commit to the droplet (design §10.4; `make deploy`).
#
# Refuses a dirty tree, builds the static linux/amd64 binary stamped with the
# commit, uploads it to /opt/hewn/releases/<sha>/hewn, switches the `current`
# symlink atomically, restarts hewn (serve snapshots and migrates before it
# listens) and waits for /up to answer `ok <sha>`. On failure it prints the
# journal and the rollback command and exits non-zero; on success it keeps
# the newest five releases.
set -euo pipefail

HOST=${HOST:-165.227.236.140}
SSH_KEY=${SSH_KEY:-$HOME/.ssh/spotr}
export HOST SSH_KEY

cd "$(dirname "$0")/.."

die() { printf 'deploy: %s\n' "$*" >&2; exit 1; }
remote() { ssh -o BatchMode=yes -i "$SSH_KEY" "aaron@$HOST" "$@"; }

# 1. A deploy is a commit, nothing else.
if [ -n "$(git status --porcelain)" ]; then
	git status --short >&2
	die "the working tree is dirty; commit or stash first"
fi
sha=$(git rev-parse HEAD)

# 2. Build, and check Go stamped exactly this commit with no local changes.
echo "== building $sha"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o build/hewn ./cmd/hewn
stamp=$(go version -m build/hewn)
printf '%s\n' "$stamp" | grep -q "vcs.revision=$sha" || die "the binary is not stamped with $sha"
printf '%s\n' "$stamp" | grep -q "vcs.modified=false" || die "the binary was built from a modified tree"

# 3. Upload to a temporary path, then install root-owned into its release directory.
echo "== uploading to $HOST"
remote "cat > /tmp/hewn-$sha" < build/hewn
remote "sudo install -D -o root -g root -m 0755 /tmp/hewn-$sha /opt/hewn/releases/$sha/hewn && rm -f /tmp/hewn-$sha"

# 4–7. Switch, restart, health-check by sha; the rollback command is printed on failure.
echo "== switching"
scripts/remote.sh switch "$sha"

echo "== pruning old releases"
scripts/remote.sh prune
echo "deployed $sha"
