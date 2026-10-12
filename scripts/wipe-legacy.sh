#!/usr/bin/env bash
# Wipe legacy Hewn (Docker, Kamal, Postgres) from the droplet. Build plan §4.5.
#
# Run once, on the host, as aaron (passwordless sudo):
#   ssh -o BatchMode=yes -i ~/.ssh/spotr aaron@165.227.236.140 'bash -s' < scripts/wipe-legacy.sh
#
# It is kept as a record of what was done; docs/droplet-inventory.md lists what it found.
# It never touches sshd, the aaron account (beyond leaving the docker group), or the firewall.
set -euo pipefail

legacy_home=/home/aaron

section() { printf '\n===== %s =====\n' "$1"; }

state() {
	section "$1: listeners"
	sudo ss -ltnp
	section "$1: docker"
	if command -v docker >/dev/null 2>&1; then
		sudo docker ps -a --format '{{.Names}}\t{{.Image}}\t{{.Status}}' || true
		sudo docker images --format '{{.Repository}}:{{.Tag}}' || true
	else
		echo "docker: not installed"
	fi
	section "$1: packages"
	dpkg -l | awk '/^ii/ {print $2}' | grep -E '^(docker|containerd|runc)' || echo "none"
	section "$1: legacy paths"
	for p in /var/lib/docker /var/lib/containerd /etc/docker /opt/containerd /storage \
		"$legacy_home/.kamal" "$legacy_home/.docker" "$legacy_home/spotr-db" "$legacy_home/hewn-db"; do
		if sudo test -e "$p"; then echo "present  $p"; else echo "absent   $p"; fi
	done
	section "$1: aaron's groups"
	id aaron
}

state before

section "containers, images, volumes, networks"
if command -v docker >/dev/null 2>&1; then
	containers=$(sudo docker ps -aq)
	if [ -n "$containers" ]; then
		# shellcheck disable=SC2086 # word splitting is intended: one id per word
		sudo docker rm -f $containers
	fi
	volumes=$(sudo docker volume ls -q)
	if [ -n "$volumes" ]; then
		# shellcheck disable=SC2086
		sudo docker volume rm -f $volumes
	fi
	networks=$(sudo docker network ls --filter type=custom -q)
	if [ -n "$networks" ]; then
		# shellcheck disable=SC2086
		sudo docker network rm $networks
	fi
	images=$(sudo docker images -aq | sort -u)
	if [ -n "$images" ]; then
		# shellcheck disable=SC2086
		sudo docker rmi -f $images
	fi
fi

section "stop and disable docker and containerd"
for unit in docker.socket docker.service containerd.service; do
	if systemctl list-unit-files "$unit" --no-legend | grep -q .; then
		sudo systemctl disable --now "$unit" || true
	fi
done

section "purge packages"
sudo DEBIAN_FRONTEND=noninteractive apt-get purge -y docker.io containerd runc
sudo rm -rf /var/lib/docker /var/lib/containerd /etc/docker /opt/containerd

section "shred secrets on disk"
# Kamal's injected env files (DB_PASSWORD, *_JWT_SECRET, *_INTERNAL_API_KEY, AIRTABLE_API_KEY, Firebase),
# the registry login Kamal left in ~/.docker, and the Postgres init script.
if [ -d "$legacy_home/.kamal/apps" ]; then
	find "$legacy_home/.kamal/apps" -path '*/env/*' -type f -print -exec shred -u {} +
fi
if [ -d "$legacy_home/.docker" ]; then
	find "$legacy_home/.docker" -type f -print -exec shred -u {} +
fi
if [ -d "$legacy_home/spotr-db/docker-entrypoint-initdb.d" ]; then
	sudo find "$legacy_home/spotr-db/docker-entrypoint-initdb.d" -type f -print -exec shred -u {} +
fi

section "remove legacy directories"
rm -rf "$legacy_home/.kamal" "$legacy_home/.docker"
sudo rm -rf "$legacy_home/spotr-db" "$legacy_home/hewn-db" /storage

section "leave the docker group"
if getent group docker >/dev/null; then
	if id -nG aaron | tr ' ' '\n' | grep -qx docker; then
		sudo gpasswd -d aaron docker
	fi
	sudo groupdel docker
fi

section "autoremove"
sudo DEBIAN_FRONTEND=noninteractive apt-get autoremove --purge -y

state after

section "verify"
if sudo ss -ltnH | awk '{print $4}' | grep -Eq ':(80|443|5432)$'; then
	echo "FAIL: something still listens on 80, 443 or 5432" >&2
	exit 1
fi
if command -v docker >/dev/null 2>&1; then
	echo "FAIL: docker is still installed" >&2
	exit 1
fi
echo "wipe complete: nothing on 80/443/5432, docker gone"
