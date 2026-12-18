#!/usr/bin/env bash
# Runs the end-to-end tests (docs/adr/0017); `make e2e` prepares the
# database and calls this. Arguments go to `playwright test`.
#
#   1. Builds the backend with the test login double and the frontend's
#      production build, once for the whole run.
#   2. Starts the backend on E2E_DATABASE_URL (a migrated *_e2e database,
#      normally empty), serving the built frontend, without Google, and
#      waits until ready.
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
# The browser runs in a container and reaches the backend on the host.
base_url=${E2E_BASE_URL:-http://host.docker.internal:$port}
# One platform for local runs and CI, so screenshots render the same.
platform=${E2E_PLATFORM:-linux/amd64}

server_log=$root/frontend/test-results/backend.log
mkdir -p "$root/backend/bin" "$(dirname "$server_log")"

echo "e2e: building the backend (testlogin) and the frontend"
(cd backend && go build -tags testlogin -o bin/e2e-server ./cmd/server)
(cd frontend && npm run build)

pw_version=$(cd frontend && node -p "require('@playwright/test/package.json').version")
image=mcr.microsoft.com/playwright:v$pw_version-noble

echo "e2e: starting the backend on port $port (log: ${server_log#"$root/"})"
# Google settings are cleared: the server runs with only the test login
# double, which it allows only in this build and with APP_ENV=test.
env APP_ENV=test AUTH_TEST_LOGIN=true PORT="$port" APP_BASE_URL="$base_url" \
	DATABASE_URL="$E2E_DATABASE_URL" GOOGLE_ALLOWED_DOMAINS=e2e.test \
	GOOGLE_CLIENT_ID= GOOGLE_CLIENT_SECRET= BOOTSTRAP_ADMIN_EMAILS= \
	TOKEN_ENCRYPTION_KEY="$(head -c 32 /dev/urandom | base64)" \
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
	if curl -fs -o /dev/null "http://localhost:$port/readyz"; then
		break
	fi
	if ! kill -0 "$server" 2>/dev/null; then
		echo "e2e: the backend exited during startup"
		exit 1
	fi
	sleep 0.5
done
curl -fsS -o /dev/null "http://localhost:$port/readyz"

echo "e2e: running Playwright $pw_version in $image ($platform)"
docker run --rm --init --ipc=host --platform "$platform" \
	--add-host=host.docker.internal:host-gateway \
	--user "$(id -u):$(id -g)" -e HOME=/tmp -e CI -e E2E_BASE_URL="$base_url" \
	-v "$root/frontend:/work" -w /work \
	"$image" node_modules/.bin/playwright test "$@"
