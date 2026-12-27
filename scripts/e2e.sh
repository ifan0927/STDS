#!/usr/bin/env bash
# Runs the end-to-end tests (docs/adr/0017); `make e2e` prepares the
# database and calls this. Arguments go to `playwright test`.
#
#   1. Builds the backend with the test login double and the frontend's
#      production build, once for the whole run.
#   2. Starts the backend on E2E_DATABASE_URL (a migrated *_e2e database,
#      normally empty), serving the built frontend without Google. It listens
#      on loopback locally (all interfaces in CI); Linux local containers use
#      the host network, while macOS and CI containers use host.docker.internal.
#      It waits until this backend, not something else on the port, is ready.
#   3. Runs Playwright in the official Docker image of the installed
#      @playwright/test version; screenshots are compared only there.
#   4. Stops the backend, whatever happened, and prints the time taken.
set -euo pipefail

cd "$(dirname "$0")/.."
root=$PWD
start=$SECONDS

: "${E2E_DATABASE_URL:?set E2E_DATABASE_URL to a migrated database}"
# Called directly too, so it refuses on its own, before anything starts, a
# database whose name does not end in _e2e (the backend writes to it).
(cd backend && go run ./cmd/e2edb -check "$E2E_DATABASE_URL")
port=${E2E_PORT:-18080}
case $port in
'' | *[!0-9]*) echo "e2e: E2E_PORT must be a port number, not '$port'" >&2; exit 1 ;;
esac
if [ "$(uname -s)" = Linux ] && [ -z "${CI:-}" ]; then
	# The Linux local default assumes standard Docker Engine host networking is
	# the machine's own; Linux Docker Desktop and rootless Docker are unsupported,
	# and E2E_BASE_URL does not change that.
	base_url_default=http://127.0.0.1:$port
	container_network=(--network host)
else
	base_url_default=http://host.docker.internal:$port
	container_network=(--add-host=host.docker.internal:host-gateway)
fi
# The browser runs in a container and reaches the backend on the host. The
# URL must lead to the backend started here, so its port is the backend's.
base_url=${E2E_BASE_URL:-$base_url_default}
authority=${base_url#*://}
authority=${authority%%[/?#]*}
if [ "$authority" = "$base_url" ] || [ "${authority##*:}" != "$port" ]; then
	echo "e2e: E2E_BASE_URL ($base_url) must name the backend's port, $port (E2E_PORT)" >&2
	exit 1
fi
# The test login double lets anyone log in as anyone, so the backend listens
# only on this machine's loopback outside CI. Linux local containers share the
# host network and use 127.0.0.1; macOS Docker Desktop forwards
# host.docker.internal to loopback. CI uses the Docker bridge gateway
# (host-gateway), which needs all interfaces on its ephemeral runner.
if [ -n "${CI:-}" ]; then
	listen_host=0.0.0.0
else
	listen_host=127.0.0.1
fi
# One platform for local runs and CI, so screenshots render the same.
platform=${E2E_PLATFORM:-linux/amd64}

server_log=$root/frontend/test-results/backend.log
mkdir -p "$root/backend/bin" "$(dirname "$server_log")"

echo "e2e: building the backend (testlogin) and the frontend"
(cd backend && go build -tags testlogin -o bin/e2e-server ./cmd/server)
(cd frontend && npm run build)

pw_version=$(cd frontend && node -p "require('@playwright/test/package.json').version")
image=mcr.microsoft.com/playwright:v$pw_version-noble

# Readiness is asked of 127.0.0.1:$port: another server already there would
# answer for a backend that then fails to start, so the port must be free.
readyz() {
	curl -fsS --connect-timeout 1 --max-time 3 -o /dev/null "http://127.0.0.1:$port/readyz"
}
if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
	echo "e2e: port $port is already in use; stop what listens there or set E2E_PORT" >&2
	exit 1
fi

echo "e2e: starting the backend on $listen_host:$port (log: ${server_log#"$root/"})"
# Google settings are cleared: the server runs with only the test login
# double, which it allows only in this build and with APP_ENV=test.
env APP_ENV=test AUTH_TEST_LOGIN=true LISTEN_HOST="$listen_host" PORT="$port" APP_BASE_URL="$base_url" \
	DATABASE_URL="$E2E_DATABASE_URL" GOOGLE_ALLOWED_DOMAINS=e2e.test \
	GOOGLE_CLIENT_ID= GOOGLE_CLIENT_SECRET= BOOTSTRAP_ADMIN_EMAILS= \
	TOKEN_ENCRYPTION_KEY="$(head -c 32 /dev/urandom | base64)" \
	IDENTITY_ENCRYPTION_KEY="$(head -c 32 /dev/urandom | base64)" \
	IDENTITY_LOOKUP_KEY="$(head -c 32 /dev/urandom | base64)" \
	STATIC_DIR="$root/frontend/dist/stds/browser" \
	backend/bin/e2e-server >"$server_log" 2>&1 &
server=$!

finish() {
	status=$?
	kill "$server" 2>/dev/null || true
	wait "$server" 2>/dev/null || true
	if [ "$status" -ne 0 ]; then
		echo "e2e: failed; last lines of the backend log:"
		tail -n 20 "$server_log" || true
		echo "e2e: report: frontend/playwright-report/index.html (traces in CI). A missing"
		echo "e2e: screenshot baseline is created with: make e2e-update-snapshots"
	fi
	echo "e2e: took $((SECONDS - start))s"
}
trap finish EXIT

for _ in $(seq 1 60); do
	if readyz 2>/dev/null; then
		break
	fi
	if ! kill -0 "$server" 2>/dev/null; then
		echo "e2e: the backend exited during startup"
		exit 1
	fi
	sleep 0.5
done
readyz
# The answer must have come from the backend started here, which would
# have exited if it could not listen on the port.
if ! kill -0 "$server" 2>/dev/null; then
	echo "e2e: the backend exited during startup; something else answered on port $port"
	exit 1
fi

echo "e2e: running Playwright $pw_version in $image ($platform)"
docker run --rm --init --ipc=host --platform "$platform" \
	"${container_network[@]}" \
	--user "$(id -u):$(id -g)" -e HOME=/tmp -e CI -e E2E_BASE_URL="$base_url" -e E2E_IN_CONTAINER=1 \
	-v "$root/frontend:/work" -w /work \
	"$image" node_modules/.bin/playwright test "$@"
