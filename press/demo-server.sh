#!/usr/bin/env bash
# Runs the server build for recording demos at http://localhost:9311: Vite serves the frontend there and proxies the
# server's routes to `gitura serve` on port 9312. The database and APP_KEY live in $GITURA_DEMO_HOME, so the demo
# account never touches your own data. GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET (from .env) are a GitHub OAuth App
# whose callback URL is http://localhost:9311/auth/github/callback; without them GitHub sign-in fails, but
# http://localhost:9311/auth/dev/login still signs you in as a test user.
set -euo pipefail

home=${GITURA_DEMO_HOME:-$HOME/.local/share/gitura-demo}
mkdir -p "$home" frontend/public
[ -s "$home/app.key" ] || (umask 077 && echo "base64:$(head -c 32 /dev/urandom | base64)" >"$home/app.key")

export APP_ENV=local APP_BASE_PATH="$home" DATABASE_URL=sqlite:demo.sqlite APP_KEY="$(cat "$home/app.key")" \
  APP_URL=http://localhost:9311 SERVER_PORT=9312 \
  GITHUB_CLIENT_ID="${GITHUB_CLIENT_ID:-unset}" GITHUB_CLIENT_SECRET="${GITHUB_CLIENT_SECRET:-unset}"

go build -tags dev,purego -o "$home/gitura-server" .
"$home/gitura-server" migrate --force

(cd frontend && WAILS_VITE_PORT=9311 GITURA_BACKEND=http://127.0.0.1:9312 exec bun run dev) &
vite=$!
trap 'kill $vite 2>/dev/null' EXIT
"$home/gitura-server" serve
