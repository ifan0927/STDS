#!/usr/bin/env bash
# Local, disposable MariaDB for the de-identified sample.
set -euo pipefail

name=stds-legacy-sample
label=org.stds.legacy-sample
db=stds_sample
port=${3:-53306}

fail() {
  echo "$1" >&2
  exit 1
}

check_sample() {
  local checks version marker file=$1
  checks=$(dirname "$0")/deidentify-check.sql
  version=$(sed -En "s/^SELECT [^;]*, '(check-v[0-9]+)' AS version;$/\1/p" "$checks")
  [[ $version =~ ^check-v[0-9]+$ ]] || fail "Expected one check version in deidentify-check.sql."
  marker="-- STDS de-identified sample, $version PASSED"
  local expected="First line must be: $marker"
  [[ -f $file ]] || fail "Sample file not found. $expected"
  [[ -r $file ]] || fail "Cannot read sample file. $expected"
  [[ -s $file ]] || fail "Empty sample file. $expected"
  # Compare bytes, including any embedded NUL, without echoing the input.
  perl -e '$_ = <STDIN>; s/\r?\n?\z//; exit($_ ne $ARGV[0])' -- "$marker" < "$file" ||
    fail "Invalid sample marker. $expected"
}

case ${1:-} in
  import) check_sample "${2:-}" ;;
  remove) ;;
  *) fail "Usage: sample-db.sh import FILE [PORT] | remove" ;;
esac

command -v docker >/dev/null || fail "Docker is required."
id=$(docker ps -aq --no-trunc --filter "name=^/$name$" --filter "label=$label=true") ||
  fail "Cannot reach Docker."
if [[ $1 == remove ]]; then
  # The image uses an anonymous volume for /var/lib/mysql.
  if [[ -n $id ]]; then
    docker rm -fv "$id" >/dev/null
  fi
  echo "No local legacy sample container or data remains."
  exit 0
fi

cleanup="Run make legacy-sample-remove before retrying."
[[ -z $id ]] || fail "$name already exists. $cleanup"
[[ $port =~ ^[1-9][0-9]{0,4}$ && $port -le 65535 ]] || fail "Invalid LEGACY_PORT."

# Fixed local-only account. Keep the generated root password inside the container.
id=$(docker run -d --name "$name" --label "$label=true" -p "127.0.0.1:$port:3306" \
  -e MARIADB_RANDOM_ROOT_PASSWORD=1 -e MARIADB_DATABASE="$db" \
  -e MARIADB_USER="$db" -e MARIADB_PASSWORD="$db" \
  mariadb:10.5.29 --character-set-server=utf8mb4 \
  --sql-mode=NO_ENGINE_SUBSTITUTION,NO_AUTO_VALUE_ON_ZERO) ||
  fail "Cannot start MariaDB. Check Docker and port $port. $cleanup"

# TCP excludes the temporary socket-only server used during initialization.
client=(docker exec -i -e MYSQL_PWD="$db" "$id" mariadb --protocol=tcp --connect-timeout=2
  --default-character-set=utf8mb4 -u "$db" "$db")
deadline=$((SECONDS + 90))
until "${client[@]}" -e 'SELECT 1' >/dev/null 2>&1; do
  (( SECONDS < deadline )) || fail "MariaDB did not become ready within 90 seconds. $cleanup"
  sleep 1
done

"${client[@]}" < "$2" >/dev/null 2>&1 || fail "Sample import failed. $cleanup"
count=$("${client[@]}" -NBe 'SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE()') ||
  fail "Could not count imported tables. $cleanup"
echo "Imported tables: $count"
echo "Connect: mariadb -h 127.0.0.1 -P $port -u $db -p $db (local password: $db)"
