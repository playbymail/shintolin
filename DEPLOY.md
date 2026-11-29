# Deploying

The game runs at <https://shintolin.pbbgaming.com> on a DigitalOcean droplet: Ubuntu 24.04, x86_64, 1 vCPU, 1 GB of memory and a 2 GB swap file.
`ssh shintolin.pbbgaming.com` logs in as root.

## Deploy

From the root of a clean checkout:

```sh
deploy/deploy.sh
```

It runs `go vet` and `go test`, cross-compiles the binary for Linux on this machine, copies it and the files under `deploy/` to the server, installs them, restarts the game, and checks that it answers.
It refuses to run with uncommitted changes, so what is deployed is always a commit.
It is safe to repeat, and is the same command for the first deploy and every later one.

The binary is built here, not on the droplet: the game needs no cgo, so `GOOS=linux GOARCH=amd64` is all it takes, and the droplet has no Go toolchain.

On the first deploy, when there is no database, the script creates one and paints `scripts/dev-map.jsonl` into it before the game starts: the development map is the production world.
It never paints over a database that exists.

## On the server

| What | Where |
|------|-------|
| The binary, `backup.sh`, `.env.production`, and the map script | `/opt/shintolin`, owned by root, readable by the `shintolin` group |
| The database, and the daily backups | `/var/lib/shintolin/shintolin.db`, `/var/lib/shintolin/backups/`, owned by `shintolin` |
| The game | `shintolin.service`, run as the `shintolin` user; it also runs the ticks |
| The backups | `shintolin-backup.timer`, daily at 04:30 UTC, keeping 14 days |
| Caddy | the Ubuntu package from Caddy's apt repository; `/etc/caddy/Caddyfile` is `deploy/Caddyfile` |

The game listens on `127.0.0.1:8080` only, and Caddy serves it on ports 80 and 443 with a certificate it gets and renews itself.
The settings are in `.env.production`; the server reads it from its working directory, `/opt/shintolin`.
Among them is `SHINTOLIN_MAX_ONLINE`, how many players may be online at once (`cmd/shintolin/README.md`).
To change a setting, change it in the repository, commit, and deploy; a restart logs nobody out, as sessions are kept in the database.
To try a value out first, put it in `/opt/shintolin/.env.production.local` on the server (for example `SHINTOLIN_MAX_ONLINE=100`) and run `systemctl restart shintolin`; that file wins over `.env.production`, and the deploy never touches it.
Nothing in production needs a secret today; one would go in `/opt/shintolin/.env.production.local`, which the deploy never touches.

`deploy/backup.sh` copies the database with the game's `backup` command, which is safe while the server runs.
Copying the database file with `cp` is not: it can catch the file and its write-ahead log out of step.
The backups are on the same droplet, so they do not survive losing it; DigitalOcean's droplet backups, or copying them off now and then, cover that:

```sh
scp 'shintolin.pbbgaming.com:/var/lib/shintolin/backups/*' tmp/backups/
```

## Running a command on the server

Run the game's commands as the `shintolin` user, from `/opt/shintolin`, so they read `.env.production` and any file they create belongs to the service:

```sh
ssh shintolin.pbbgaming.com
cd /opt/shintolin
runuser -u shintolin -- ./shintolin -env production admin set-admin <player name>
runuser -u shintolin -- ./shintolin -env production admin admins
```

Running them as root could leave the database's `-wal` and `-shm` files owned by root, which stops the server writing.

Other things worth knowing:

```sh
systemctl status shintolin            # is it running
journalctl -u shintolin -f            # its log, including each tick
systemctl list-timers shintolin-backup.timer
systemctl status caddy
```

## Restoring a backup

```sh
systemctl stop shintolin
cd /var/lib/shintolin
mv shintolin.db shintolin.db.broken && rm -f shintolin.db-wal shintolin.db-shm
install -o shintolin -g shintolin -m 0640 backups/<the backup>.db shintolin.db
systemctl start shintolin
```

The ticks that fell due while the game was down run once when it starts.
