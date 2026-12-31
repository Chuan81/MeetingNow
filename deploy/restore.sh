#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# != 2 || $1 != --confirm || ! -f $2 ]]; then
    echo "Usage: deploy/restore.sh --confirm backups/meetingnow-....sql.gz" >&2
    exit 2
fi
archive=$2
# Read the whole stream to verify gzip integrity and both dump markers.
if ! gzip -dc -- "$archive" | awk '
    NR == 1 { valid = ($0 == "-- MeetingNow backup v1") }
    END { exit !(valid && NR > 2 && $0 == "-- MeetingNow backup complete") }
'; then
    echo "Invalid or incomplete MeetingNow backup" >&2
    exit 1
fi

compose() { docker compose --env-file .env "$@"; }
compose up -d --wait db
trap 'echo "Restore interrupted. Check database and service status before restarting." >&2' ERR
compose stop frontend backend
echo "Pre-restore backup:"
bash deploy/backup.sh

# Replace the entire schema so tables absent from the backup cannot survive.
{
    printf '%s\n' 'DROP DATABASE IF EXISTS meetingnow;' \
        'CREATE DATABASE meetingnow CHARACTER SET utf8mb4;' 'USE meetingnow;'
    gzip -dc -- "$archive"
} | compose exec -T db sh -ec '
    export MYSQL_PWD="$MYSQL_PASSWORD"
    exec mysql --binary-mode --default-character-set=utf8mb4 -u "$MYSQL_USER"
'
compose up -d --wait
trap - ERR
compose ps
