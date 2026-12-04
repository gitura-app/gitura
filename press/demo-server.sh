#!/usr/bin/env bash
# Runs gitura in a browser tab (Wails server mode) for recording demos, at http://localhost:9311.
# Config, data and keyring live in $GITURA_DEMO_HOME, so the demo account never touches your own sign-in.
set -euo pipefail

home=${GITURA_DEMO_HOME:-$HOME/.local/share/gitura-demo}
vite_port=${WAILS_VITE_PORT:-9246}
mkdir -p "$home"/{cfg,data,cache,run} frontend/public
chmod 700 "$home/run"

go build -tags dev,server -ldflags "-X main.githubClientID=${GITHUB_CLIENT_ID:?set GITHUB_CLIENT_ID in .env}" -o "$home/gitura-server" .

(cd frontend && WAILS_VITE_PORT=$vite_port exec bun run dev) &
vite=$!
trap 'kill $vite 2>/dev/null' EXIT

# A private session bus with its own keyring, unlocked up front so no prompt blocks the token lookup.
# gnome-keyring only creates the login keyring for a non-empty password; this one guards a demo account only.
env XDG_CONFIG_HOME="$home/cfg" XDG_DATA_HOME="$home/data" XDG_CACHE_HOME="$home/cache" XDG_RUNTIME_DIR="$home/run" GIO_USE_VFS=local \
  WAILS_SERVER_PORT=9311 FRONTEND_DEVSERVER_URL="http://127.0.0.1:$vite_port" \
  dbus-run-session -- sh -c 'printf demo | gnome-keyring-daemon --daemonize --unlock --components=secrets >/dev/null && exec "$0"' "$home/gitura-server"
