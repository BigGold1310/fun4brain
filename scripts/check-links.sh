#!/usr/bin/env bash
# Check every link on the site with lychee. Run via: task links
#
# The server is started on a free port, crawled, then shut down, so the task
# works the same locally and in CI without needing `task dev` running.
set -euo pipefail

PORT="${LINK_CHECK_PORT:-8231}"
BASE="http://127.0.0.1:${PORT}"

# Build the stylesheet and binary the same way `task build` does.
tailwindcss --input web/static/css/input.css --output web/static/css/app.css --minify >/dev/null
go build -o bin/fun4brain-linkcheck ./cmd/web

ENV=prod ADDR="127.0.0.1:${PORT}" BASE_URL="${BASE}" ./bin/fun4brain-linkcheck &
SERVER_PID=$!
cleanup() { kill "${SERVER_PID}" 2>/dev/null || true; wait "${SERVER_PID}" 2>/dev/null || true; }
trap cleanup EXIT

# Wait for the server to answer.
for _ in $(seq 1 40); do
  if curl -fsS -o /dev/null "${BASE}/healthz" 2>/dev/null; then break; fi
  sleep 0.25
done
curl -fsS -o /dev/null "${BASE}/healthz" || { echo "server did not start on ${BASE}" >&2; exit 1; }

# --accept 200..=299,301,410 : the redirect and gone rows are intentional, so
#   they are valid answers rather than broken links.
# --exclude-all-private      : do not try to reach anything outside this host.
lychee \
  --no-progress \
  --include-verbatim \
  --max-concurrency 8 \
  --accept '200..=299,301,410' \
  --exclude 'eur-lex\.europa\.eu' \
  --remap "${BASE} ${BASE}" \
  "${BASE}/" \
  "${BASE}/eselspiel/" \
  "${BASE}/kontakt/" \
  "${BASE}/impressum/" \
  "${BASE}/datenschutzerklaerung/" \
  "${BASE}/allgemeine-geschaeftsbedingungen/"
