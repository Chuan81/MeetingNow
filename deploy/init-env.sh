#!/usr/bin/env bash
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
tmp=$(mktemp .env.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
while IFS= read -r line; do
    case "$line" in
        MYSQL_ROOT_PASSWORD=|MYSQL_PASSWORD=|MEETINGNOW_JWT_SECRET=)
            secret=$(openssl rand -hex 32)
            line+=$secret
            ;;
    esac
    printf '%s\n' "$line"
done < .env.example > "$tmp"
# Atomic creation, refusing to overwrite an existing configuration.
ln -T "$tmp" .env
