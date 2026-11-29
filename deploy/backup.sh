#!/bin/sh
# Writes a dated copy of the production database and deletes copies older
# than KEEP_DAYS. Run by shintolin-backup.service as the shintolin user; the
# copy is made by the game's own backup command, which is safe while the
# server runs. See DEPLOY.md.
set -eu

BACKUPS=/var/lib/shintolin/backups
KEEP_DAYS=14

mkdir -p "$BACKUPS"
cd /opt/shintolin
./shintolin -env production backup "$BACKUPS/shintolin-$(date -u +%Y%m%dT%H%M%SZ).db"
find "$BACKUPS" -name 'shintolin-*.db' -type f -mtime +"$KEEP_DAYS" -delete
