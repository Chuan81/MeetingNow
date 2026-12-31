#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ "$(git branch --show-current)" != main || -n "$(git status --porcelain)" ]]; then
  echo "Expected a clean main checkout. Commit or save local changes before updating." >&2
  exit 1
fi
git fetch origin main
git merge-base --is-ancestor HEAD FETCH_HEAD
echo "Before upgrade: $(git rev-parse HEAD)"
bash deploy/backup.sh
git merge --ff-only FETCH_HEAD
bash deploy/install.sh
