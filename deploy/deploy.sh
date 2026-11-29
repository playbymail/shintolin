#!/usr/bin/env bash
# Builds the game for Linux on this machine and installs it on the server.
#
#   deploy/deploy.sh [host]        # host defaults to shintolin.pbbgaming.com
#
# Run from the root of a clean checkout. It runs the checks, cross-compiles,
# copies the binary and the files under deploy/ to the server over ssh (as
# root), installs them, and restarts the game. It is safe to repeat.
#
# On the first deploy, when the server has no database yet, it creates one
# and paints scripts/dev-map.jsonl into it before the game starts. It never
# paints over an existing world. See DEPLOY.md.
set -euo pipefail

HOST=${1:-shintolin.pbbgaming.com}
STAGE=tmp/deploy

cd "$(git rev-parse --show-toplevel)"

if [[ -n "$(git status --porcelain)" ]]; then
	echo "deploy: the working tree has uncommitted changes; commit them first" >&2
	exit 1
fi

echo "== checks"
go vet ./...
go test ./...

echo "== build $(git rev-parse --short HEAD)"
rm -rf "$STAGE"
mkdir -p "$STAGE/scripts"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$STAGE/shintolin" ./cmd/shintolin
cp .env.production deploy/backup.sh deploy/Caddyfile \
	deploy/shintolin.service deploy/shintolin-backup.service deploy/shintolin-backup.timer \
	"$STAGE/"
cp scripts/dev-map.jsonl "$STAGE/scripts/"

echo "== copy to $HOST"
ssh "root@$HOST" 'rm -rf /root/shintolin-deploy'
scp -q -r "$STAGE" "root@$HOST:/root/shintolin-deploy"

echo "== install on $HOST"
ssh "root@$HOST" 'bash -s' <<'REMOTE'
set -euo pipefail
cd /root/shintolin-deploy

id shintolin >/dev/null 2>&1 ||
	useradd --system --home-dir /var/lib/shintolin --shell /usr/sbin/nologin shintolin

install -d -o root -g shintolin -m 0750 /opt/shintolin /opt/shintolin/scripts
install -d -o shintolin -g shintolin -m 0750 /var/lib/shintolin
install -o root -g shintolin -m 0750 shintolin /opt/shintolin/shintolin.new
mv -f /opt/shintolin/shintolin.new /opt/shintolin/shintolin
install -o root -g shintolin -m 0750 backup.sh /opt/shintolin/backup.sh
install -o root -g shintolin -m 0640 .env.production /opt/shintolin/.env.production
install -o root -g shintolin -m 0640 scripts/dev-map.jsonl /opt/shintolin/scripts/dev-map.jsonl
install -o root -g root -m 0644 shintolin.service shintolin-backup.service shintolin-backup.timer \
	/etc/systemd/system/

game() { (cd /opt/shintolin && runuser -u shintolin -- ./shintolin -env production "$@"); }

if [[ ! -e /var/lib/shintolin/shintolin.db ]]; then
	echo "no database: creating it and painting the map"
	systemctl stop shintolin 2>/dev/null || true
	game initdb
	game play scripts/dev-map.jsonl >/dev/null
fi

caddy validate --config Caddyfile --adapter caddyfile >/dev/null 2>&1 || {
	caddy validate --config Caddyfile --adapter caddyfile; exit 1; }
install -o root -g root -m 0644 Caddyfile /etc/caddy/Caddyfile

systemctl daemon-reload
systemctl enable --quiet shintolin shintolin-backup.timer
systemctl restart shintolin
systemctl start shintolin-backup.timer
systemctl reload caddy

for _ in $(seq 1 20); do
	curl -fsS -o /dev/null http://127.0.0.1:8080/healthz && break
	sleep 0.5
done
curl -fsS -o /dev/null http://127.0.0.1:8080/healthz || {
	echo "the game did not answer on 127.0.0.1:8080" >&2
	journalctl -u shintolin -n 20 --no-pager >&2
	exit 1
}
echo "running $(/opt/shintolin/shintolin version)"
rm -rf /root/shintolin-deploy
REMOTE

echo "== deployed to https://$HOST"
