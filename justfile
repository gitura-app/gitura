set dotenv-load

client_id := env("GITHUB_CLIENT_ID", "")

# Copy .env.example to .env (run this once after cloning).
init:
    #!/usr/bin/env sh
    if [ -f .env ]; then
        echo ".env already exists, skipping."
    else
        cp .env.example .env
        echo "Created .env — set GITHUB_CLIENT_ID only to use your own OAuth app."
    fi

# Start the development server with hot reload (Vite on $WAILS_VITE_PORT, default 9245).
dev client_id=client_id:
    GITHUB_CLIENT_ID={{ quote(client_id) }} wails3 dev -config ./build/config.yml

# Build the app for the current platform.
build client_id=client_id:
    GITHUB_CLIENT_ID={{ quote(client_id) }} wails3 build

# Build bin/gitura-server, the multi-user server build (`gitura-server serve`); needs no GTK or WebKit, which purego keeps out.
build-server:
    git submodule update --init landing
    cd frontend && bun install --frozen-lockfile && bun run build
    go build -tags purego -o bin/gitura-server .

# Regenerate the frontend bindings after changing a bound method or its types.
bindings:
    wails3 task common:generate:bindings

# Run the checks CI runs: Go tests, lint and vets of every build, then the frontend's lint, dead-code check, type-check, tests and build.
check:
    CGO_ENABLED=1 go test -race -count=1 -coverprofile=coverage.out ./internal/... ./tests/... ./database/...
    CGO_ENABLED=1 GOFLAGS=-tags=dev golangci-lint run
    CGO_ENABLED=1 go vet -tags purego,dev ./...
    CGO_ENABLED=0 go vet -tags bridge .
    cd frontend && bun install --frozen-lockfile && bun run lint && bun run knip && bun run typecheck && bun run test && bun run build

# Regenerate the app icons (PNG, Windows .ico, macOS .icns, the web push icon) from frontend/src/assets/images/logo.svg.
icons:
    #!/usr/bin/env sh
    set -eu
    src=frontend/src/assets/images/logo.svg
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    # appicon.png keeps the transparent 100px margin macOS icons need; the Windows sizes are full-bleed.
    resvg -w 824 "$src" "$tmp/824.png"
    magick "$tmp/824.png" -background none -gravity center -extent 1024x1024 build/appicon.png
    for s in 16 24 32 48 64 128 256; do resvg -w "$s" "$src" "$tmp/$s.png"; done
    # Web push notifications show icon.png; the PWA manifest lists both.
    resvg -w 192 "$src" frontend/public/icon.png
    resvg -w 512 "$src" frontend/public/icon-512.png
    icotool -c -o build/windows/icon.ico "$tmp/16.png" "$tmp/24.png" "$tmp/32.png" "$tmp/48.png" "$tmp/64.png" "$tmp/128.png" -r "$tmp/256.png"
    # wails3 always writes a .ico too; the full-bleed one above is kept instead.
    wails3 generate icons -input build/appicon.png -macfilename build/darwin/icons.icns -windowsfilename "$tmp/unused.ico"

# Run gitura in a browser tab at http://localhost:9311 for recording demos, signed in as the demo account.
demo-server:
    ./press/demo-server.sh

# Regenerate frontend/src/types/model.ts from internal/model after changing a type the JSON routes return.
types:
    go tool tygo generate
