#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
mkdir -p backups
tmp=$(mktemp "backups/meetingnow-$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
trap 'rm -f -- "$tmp"' EXIT

dump_database() {
    printf '%s\n' '-- MeetingNow backup v1'
    docker compose --env-file .env exec -T db sh -ec '
        export MYSQL_PWD="$MYSQL_PASSWORD"
        exec mysqldump --single-transaction --quick --no-tablespaces \
            --set-gtid-purged=OFF --hex-blob --default-character-set=utf8mb4 \
            -u "$MYSQL_USER" "$MYSQL_DATABASE"
    ' || return 1
    printf '%s\n' '-- MeetingNow backup complete'
}

dump_database | gzip > "$tmp"
gzip -t "$tmp"
mv -- "$tmp" "$tmp.sql.gz"
printf '%s\n' "$tmp.sql.gz"
