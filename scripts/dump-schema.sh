#!/usr/bin/env bash
# Writes the structure of a migrated database to docs/generated/schema.sql
# (docs/adr/0023); `make generate` prepares the database and calls this.
# The arguments are the command that runs pg_dump next to the database: it
# must be the server's own version, and the host may have none.
# Usage: dump-schema.sh <command to run pg_dump> [args...]
set -euo pipefail

cd "$(dirname "$0")/.."
out=docs/generated/schema.sql
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

{
	echo '-- 資料庫結構'
	echo '-- 本檔由 make generate 產生，請勿手動修改。來源：依序執行 backend/migrations/ 的所有 migration。'
	# pg_dump picks a random \restrict key unless given one, and names the
	# exact server and client versions; neither says anything about the schema.
	"$@" --schema-only --no-owner --restrict-key=stds --exclude-table='goose_db_version*' |
		sed -E '/^-- Dumped (from database|by pg_dump) version /d'
} >"$tmp"

# Written only once the dump succeeded, keeping the file's own mode.
cat "$tmp" >"$out"
