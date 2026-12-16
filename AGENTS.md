# gitura Development Guidelines

## Technologies

- **Language**: Go 1.27+; the Go module is `app`, as Laravel Go requires
- **Backend**: Laravel Go (`go.laravel.com`, beta 0.x: pin the version, budget upgrades). One `http.Handler` serves both builds: `gitura serve` (the server build, many GitHub users in browser tabs) and the desktop window, which hands `/ui/*` to the same handler in-process. Docs ship with the module at `$(go env GOMODCACHE)/go.laravel.com@<version>/docs/`
- **UI Framework**: Wails v3.1 (WebView-based desktop app; GTK4 + WebKitGTK 6.0 on Linux). The `wails3` CLI is a Go tool dependency in `go.mod` (the Nix shell wraps it; elsewhere `go install tool` puts it on `PATH`); builds run through `Taskfile.yml`, `build/**/Taskfile.yml` and `build/config.yml`. The server build is the same binary built with `-tags purego` (which keeps Wails' GTK/WebKit code out) and run as `gitura serve`: Laravel serves `frontend/dist` and the JSON routes to browser tabs, with no Wails runtime in the tab
- **Frontend**: Vue 3 + TypeScript 6 (Vite); runtime from `@wailsio/runtime`. TypeScript stays on 6.x because vue-tsc cannot run on TypeScript 7 yet
- **Component Library**: shadcn-vue + Tailwind CSS v4; icons from `@lucide/vue`
- **GitHub API Client**: `github.com/google/go-github/v93`
- **Auth**: desktop, GitHub OAuth 2.0 Device Flow; server, an OAuth App's web flow with the `repo` scope through Laravel's social login
- **Frontend types**: `tygo` generates `frontend/src/types/model.ts` from `internal/model` (`just types`)
- **Testing**: `go test` + `testify`; `httptest` for HTTP fixture recording
- **Linting**: `golangci-lint` with `.golangci.yml`

## Project Structure

See the tree in README.md. Root holds Laravel Go's stock tree (`bootstrap/`, `routes/`, `handlers/`, `models/`, `database/migrations/`, `services/`, `commands/`, `tests/`), where its `make:*` generators write; what other tooling requires there: `main.go` and `assets*.go` (`//go:embed` cannot reach parent directories, so they must sit beside `frontend/dist` and `build/`), `Taskfile.yml`, `go.mod`, `tygo.yaml`, release-please, Nix, lint and just configs; and `skills/`, the agent skills other projects install (keep `skills/gitura-guided-review` in step with the MCP tools and the tour format in `internal/guide`, `skills/gitura-design-grill` with the grill MCP tools and validation in `internal/grill`, and `skills/gitura-inbox` with the inbox MCP tools, CLI, item validation and response message in `internal/inbox`), `landing/`, a submodule of the website repo (gitura-app.github.io), whose `index.html` only the server build embeds (`landing_server.go`) and shows guests at `/` (`routes.Web`), with `data-server` on `<html>` to swap its downloads for sign-in (`.server-only`/`.desktop-only`) and its media pointed at the website; and `press/`, the media kit and the sources of the promo videos (recorded with the `demo-videos` skill; `just demo-server` runs the app in a browser tab for it). For screenshots of signed-in pages, run `just demo-server` and open `http://localhost:9311/auth/dev/login`, which signs the tab in as a test user without GitHub; the route exists only in a `dev`-tagged build with `APP_ENV=local`.

- `main.go` hands Laravel commands (`serve`, `migrate`, anything with a `:`) to `laravel.Run(bootstrap.Options(...))`; otherwise it opens the window with `bootstrap.NewDesktop`, whose database, `APP_KEY` (in the keyring) and local-user guard live in `bootstrap/`. `-tags bridge` swaps `main.go` for `bridge.go`, the flake's headless `bridge` package: only `gitura mcp [login] --server` (`mcp.go`) and `gitura inbox --server` (`inbox.go`), both shared by both builds, built with `CGO_ENABLED=0`, so it links no Wails or GTK and embeds neither the frontend nor the landing page; keep `mcp.go` and `inbox.go` free of Wails and the desktop database.
- The frontend reaches the backend through JSON routes under `/ui` (`routes/`, one file per feature; handlers in `handlers/<feature>/` call the signed-in user's `*app.App` via `ui.Workspace(r)` and answer errors with `ui.Fail`, which maps the `validation:`/`notfound:`/`conflict:`/`auth:`/`github:` prefixes to statuses), from typed clients in `frontend/src/api/` named like the methods they call. Wails bindings remain only for what needs the desktop: dialogs, windows, local repositories, runs, launch and the device flow. A route that reads local files or runs commands is registered only on the desktop (`spa == nil` in `routes.Web`): the server build never touches its own disk or runs anything for a user.
- Live updates: subscribe with `onEvent(name, fn)` (`lib/events.ts`), never `Events.On`. It uses Wails events in the window and the server build's per-user event stream (`/ui/events`, fed by `internal/live`) in a tab; on the Go side every event goes through `a.emit`.
- Notifications: the inbox, guide and grill stores call `OnNotice` with a `model.Notice` when an agent posts an item, starts a review, adds stops, starts a grill, asks questions or replies (a following inbox store reports posts from its poll instead, so `gitura inbox post` from a script is caught too); runs call `a.runNotice`. `internal/app/notify.go` gates each kind on the `notify_<kind>` toggle (on unless set off): the desktop shows a Wails notification from the window serving agents only, unless it is focused, and a click queues a launch; the server build emits `notice` on the user's event stream, which a desktop following it shows under its own toggles, and sends web push through `App.Push`. Give a new agent action worth a notification an `OnNotice` call in its store, not in its MCP tool, so every caller hits it.
- The server build keeps one `*app.App` per user (`services/services.go`, `app.ForUser`); every store is scoped to one user ID, and every table has a `user_id` owner. Feature tests in `tests/feature` prove a second user can't reach the first user's rows. Deleting a user deletes their rows through `user_id`'s cascade, so give every new table's `user_id` `Constrained().CascadeOnDelete()`; `TestDeleteAccount_*` checks every table.
- Open sign-up guards (server build only; zero on the desktop): `services.Guards`, read from `GITURA_*` env vars in `services/services.go`. Rate limits and `last_seen_at` are middleware in `handlers/account`; quotas are `guide.Limits` on each store (`Limits` field, set by `app.ForUser`), checked in the stores' create paths so routes and MCP both hit them. The waitlist, admit and idle-deletion commands live in `models/account.go` and `commands/` (listed in `commands.All`, scheduled in `commands.Schedule`).
- Web push (server build only): `services.WebPush` holds the `GITURA_VAPID_*` keys; when set, `perUser.For` sets each `*app.App`'s `Push` to `push.Send` (`internal/push`) in a goroutine. Browsers subscribe through `/ui/push` (`handlers/push`, rows in `push_subscriptions`, `models/push.go`); `vapid:keys` prints a key pair. A subscription belongs to the account that turned it on and is never moved to another: signing out unsubscribes the browser, and a browser holding another account's subscription drops it at sign-in.
- `App` in `internal/app` is registered as a Wails service; only binding methods may be exported on `App`, since Wails exposes every exported method to the frontend. The exception is `ServiceStartup`, a Wails lifecycle hook that is not bound.
- Backend→frontend events are registered with typed payloads via `application.RegisterEvent` in `internal/app/app.go`; register any new event there.
- Guided reviews live in `internal/guide`: the `tour.json` format and its validation (`ParseTour`/`NormalizeTour`, the one validator for MCP input and shared files), the SQLite store with its per-review event log, and the MCP server. The main window serves that MCP server on a Unix socket (`guide.SocketPath`); `gitura mcp` (handled in `main.go` before Wails starts) is the stdio bridge agents run. MCP tools and frontend bindings both go through `guide.Store`, which emits `guide:updated` on every change. `guide.FollowTables` is the shared poller that reports other windows' changes to a store; give a new store's tables to it rather than writing another.
- Design grills live in `internal/grill`: question and answer validation (`question.go`), the SQLite store with its per-grill event log (agent side in `agent.go`, user side in `user.go`), and the MCP tools, which `grill.MCPTools` adds to the guide MCP server through `guide.MCPTools`. `grill.Store` emits `grill:updated`; an agent's `start_grill` emits `grill:open`.
- The inbox lives in `internal/inbox`: item validation and the response `Message` (`post.go`), the SQLite store with its event log (`store.go`), the MCP tools, which `inbox.MCPTools` adds to the guide MCP server through `guide.MCPTools`, and the `gitura inbox` command (`cli.go`, run from `main.go` before Wails starts, straight against the database through `inbox.Local`, or with `--server`/`GITURA_SERVER` against a server through `remote.Inbox`). `inbox.Store` emits `inbox:updated` and follows other processes' writes with `guide.FollowTables`. A response's reply command runs through `runner.RunArgv` (argv, no shell, message on stdin) in `internal/app/inbox.go`, as a run in the run panel. With no app listening on the socket, `gitura mcp` serves all three tool sets in-process over SQLite (`internal/app/mcp_local.go`), so posting never opens a window; starting a review or grill there launches the app with `--open-guide` or `--open-grill`.
- MCP on the server build: `routes/mcp.go` mounts the go-sdk streamable HTTP handler (stateless) at `/mcp` (`handlers/mcp`) as a `Bare` route, beside MCP sign-in (`handlers/oauth`: metadata, dynamic client registration, the consent page in the web group, token and revocation; clients, codes and token hashes in `models/oauth.go`). A bearer token resolves to its user, whose `*app.App` serves `app.AgentServer`: the same tools as the desktop socket, with `reply_command`, `html_path` and `tour_path` refused (`internal/app/mcp_remote.go`; refuse any new parameter that reads a file or runs a command there too). `gitura mcp --server <url>` is the remote bridge in `internal/remote`: it re-serves the server's tools on stdio, signs in through the browser, keeps the token in the keyring (`keyring.ServerSignIn`), or in a file under the state directory when no Secret Service is reachable, `--sign-in-file` is given or that server's file already exists (`keyring.SignInStore`; `gitura mcp login` signs in from a headless terminal) and inlines `html_path`/`tour_path` (keep `remote.localFiles` in step with such parameters). Bridge replies: the bridge strips a post's `reply_command`, keeps it under `$XDG_STATE_HOME/gitura/bridge/` (`internal/remote/replies.go`) and sends `bridge_reply: true`, which the server's `bridgeReply` middleware turns into the item's `reply_client`/`reply_host` (the token's OAuth client); `Store.Respond` queues such items' responses in `inbox_replies`, and the bridge long-polls them at `/mcp/replies` (`handlers/mcp/replies.go`), marks each started (`/mcp/replies/start`, `Store.StartReply`), runs it, and POSTs the result back (`Store.FinishReply`). Stop in the tab (`Store.StopReplies`) deletes a queued reply or flags a running one, which the next poll hands the bridge. Only the bridge holding `poll.lock` in that directory runs replies, it starts with `?all=1` to settle runs a dead bridge left, and a journal per reply keeps one from running twice. `gitura inbox --server` (`remote.Inbox`) is not a bridge but shares one's sign-in and reply state: it calls the server's inbox tools, strips and keeps `reply_command` the same way, and leaves running it to the host's bridge. A refresh rotates both tokens, so `signIn` re-reads the stored sign-in under `sign-in.lock` before each use rather than trusting its own copy.
- Desktop following a server: Settings → Server (`ConnectServer`/`DisconnectServer`/`GetServerLink` in `internal/app/server.go`; `gitura connect [--callback-port N] <url>` and `gitura disconnect` do the same through `app.LinkServer`/`app.UnlinkServer`, which a running app picks up at its next start) signs the app in to a gitura server with an OAuth sign-in of scope `app` (`models.ScopeApp`; agents' are `mcp`), saves its address as `server` in `settings.toml`, and keeps the token in the keyring under the server's `/api` (`remote.Server`, `internal/remote/server.go`). It then signs the bridge on that machine in without a second consent: `Server.SignInBridge` trades the app's access token at `/oauth/token` (RFC 8693 token exchange, `models.ExchangeAppToken`; only an `app` token can be traded, only for an `mcp` sign-in) and saves the result where `gitura mcp` keeps its sign-in. Disconnect revokes both, keeping the bridge's client ID so replies queued for it still reach it after a later sign-in. Scopes never cross: `handlers/mcp`'s `verify` takes only `mcp` tokens, and the server build's `/api` routes (`routes/api.go`, guarded by `oauth.AppUser`) only `app` ones, so an agent can't answer its own questions. `/api` serves `agentRoutes` (the inbox, guide and grill routes, `routes/inbox.go`) and `/events`; the desktop registers the same `agentRoutes` under `/ui` behind `ui.FollowServer`, which forwards them to `/api` while the app follows a server (`app.ServerForward`), so a route added there must work on both. Bindings that read a review or grill outside those routes ask the server through `a.server()` (`GetGuide`, `ExportGuide`, `createImported`, `grillDocPath`); give a new one the same branch. The app reads the server's `/api/events` and passes `inbox:updated`, `guide:updated`, `grill:updated`, `guide:open` and `grill:open` on through `a.emit` (`relayed`; add a new event of these features there). Without `--server`, `gitura mcp` and `gitura inbox` use the `server` setting, and the bridge starts the app (`launchApp`, nil in the `bridge` build) after `start_review`/`start_grill` when the app follows that server and isn't running.
- Server build in the frontend: `serverBuild()` (`lib/serverBuild.ts`, read from `/ui/build` once before mount, synchronous) is true in a server build's tab, which has no Wails runtime: nothing reachable there may call a Wails binding or `@wailsio/runtime`, at mount or on a click. Hide what only the desktop can do (local reviews and checkouts, commands and the run panel, project folders, window buttons, the launch and `--focus` paths), or use the browser's equivalent: open links with `openExternal(url)` and copy with `copyText(text)` (`lib/openExternal.ts`), import a tour through a file input and `ImportGuide(content)`, save one as a download from `ExportGuide(id, withResults)`. Specs cover the branches (`App.spec.ts`, `SettingsPage.account.spec.ts`, `GuidePage.spec.ts`).
- Generated bindings live in `frontend/src/bindings/` (committed, do not edit); regenerate with `just bindings` after changing a bound method or its types.
- Go test fixtures go in the package's `testdata/`.
- Frontend components are grouped by feature folder under `frontend/src/components/`.

## Skills

Project skills live in `.agents/skills/` (`.claude/skills` links there). Load the relevant one when working in its area:

- `writing-laravel-go-apps`: locating the version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models`: models, queries, relationships, forward-only migrations, the schema builder, and factories.
- `validation-and-input`: typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization`: session and request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows`: queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps`: feature tests, database and factory setup, faking subsystems, and testing jobs and scheduled code directly.
- `upgrading-laravel-go`: upgrading `go.laravel.com` and applying the changes in the bundled `docs/upgrade.md`.
- `ui-flow`: motion and transitions for frontend state changes.
- `demo-videos`: recording and editing the gitura demo videos and feature clips.

The Laravel Go skills come from the `laravel/go` skeleton at the pinned version; refresh them from its matching tag when upgrading. Its `inertia-frontend` skill is left out because the frontend is Vue in `frontend/`, not Inertia.

## Commands

```bash
# Development (hot-reload; Vite on port 9245, override with WAILS_VITE_PORT)
just dev

# Frontend package scripts (run from ./frontend)
bun install
bun run dev
bun run build

# Run Go tests
go test ./...

# Run tests with coverage
go test -coverprofile=coverage.out ./...

# Lint
golangci-lint run

# Build (current platform) → bin/
just build

# Build the server (browser-tab UI, no GTK/WebKit) → bin/gitura-server
just build-server

# Regenerate the frontend bindings in frontend/src/bindings/
just bindings   # or: wails3 task common:generate:bindings

# Regenerate frontend/src/types/model.ts after changing internal/model
just types

# Serve the server build on 127.0.0.1:8000, or run a Laravel command (make:migration, route:list, migrate)
go run -tags purego . serve

# Regenerate build/appicon.png, build/windows/icon.ico, build/darwin/icons.icns and frontend/public/icon.png from frontend/src/assets/images/logo.svg
just icons
```

## Package Manager

- Frontend commands MUST use **Bun** (`bun run ...`) for this repo.
- Reason: the frontend workspace is Bun-managed (`frontend/bun.lock` present).
- Do not use `npm run ...` in normal workflows.

## Releases

release-please bumps the major version for a breaking commit (`type!:` or a `BREAKING CHANGE:` footer), and we don't want that. Give every breaking commit a `Release-As: X.Y.0` footer naming the next minor version (the manifest's version with the minor bumped), so the change still lands under "⚠ BREAKING CHANGES" but ships as a minor release. PRs merge with merge commits, which keep the footer; a squash merge would lose it.

## Code Style

Go: Follow idiomatic Go conventions enforced by `gofmt`, `golint`, `go vet`.
- Every exported symbol MUST have a doc comment
- Cyclomatic complexity per function MUST NOT exceed 10
- Test names MUST follow `TestFunctionName_Scenario_ExpectedOutcome`

Frontend: TypeScript strict mode. shadcn-vue components are the single source of
UI primitives — no ad-hoc inline styles.

Vim keys (`composables/useVimKeys.ts`): mark each new page region `data-vim-pane`
so Ctrl+H / Ctrl+L can reach it, and mark the focusable rows of a list that has
no arrow-key handling of its own `data-vim-item` so `j` / `k` step through them.

Layout: build pages from `components/layout/` so screens stay uniform. Page actions go
in the title strip through `TitleActions`, never in a bar of their own. Under it a page
or pane gets at most one `PageToolbar` (40px, controls are Button `size="xs"` / `"icon-xs"`). A list pane
on the left is a `SidePane`, its rows styled with `lib/listRow.ts`; a page that lists things of one kind is an
`IndexPage`, with an `EmptyNote` while empty; a centred error (with Retry), loading, empty or message fill is a
`PageState`. A box where the user writes to an agent is a `Composer`, the last child of its scrolling pane's
content (no bottom padding on the scroller, or it floats short of the edge). Two- or three-way switches are a
`SegmentedSwitch`, small uppercase headings a `SectionHeading`, and key hints a `ShortcutHint`. Never hand-set
a Button's height or a Badge's text size: use their size variants.

Phones (below Tailwind `md`, `useMobile()` in `composables/useMobile.ts`): `BottomNav` replaces the rail, and a list
pane beside a detail pane shows one at a time. Hide the list with `SidePane`'s `mobile-hidden` and the detail with
`max-md:hidden` while nothing is selected, don't auto-select on a phone, and call `usePaneBack(open, 'Back to …', close)`
so the title strip's arrow closes the detail (nested views stack, innermost first). Small Button sizes, `PageToolbar`, `SegmentedSwitch` and the title strip grow to touch size below `md` on their own, and the strip puts a PR's title on a row of its own. Use `useMobile()` for behaviour and
`max-md:` classes for layout; hover-only controls get `max-md:opacity-100`. Desktop must not change.

Colour: success, warning and diff colours are the `success`, `warning`, `diff-add|del` (text) and
`diff-add-bg|del-bg` (tints, with an opacity) tokens in `style.css`, never palette classes such as
`text-green-600`.

Motion: durations and easing come from the tokens in `frontend/src/style.css`
(`duration-faster|fast|base|slow|slower`; `ease-out` is the default). Time
`animate-in` / `animate-out` with `animation-duration-*`, since a bare
`duration-*` turns on `transition: all`. Name the properties in every
transition. Shared transition presets and helpers (collapse, crossfade,
`Reveal`, `GlideList`, `SwapBox`, `BusyLabel`) live in
`frontend/src/components/motion/`; reuse them before writing a new one.
Showpiece effects use the `wow-*` utilities in `style.css` (spring `ease-spring`,
`duration-show`) and `motion/wow.ts` (`v-pointer`, `confetti`, `viewTransition`,
`reducedMotion()`). Effect colours are only the `wow-1|2|3` tokens (emerald family
from the logo). A view transition sets `html[data-vt="<name>"]` while it runs and
scopes its `::view-transition-*` rules to it. Settings → Appearance → Effects is off by default; off sets
`html[data-effects="off"]`: `reducedMotion()` then returns true, and `style.css` keeps
only `animate-in` / `animate-out` and transitions, so gate script effects on `reducedMotion()`.
Backdrop blur only goes behind the `glass:` variant (Effects on, and not on WebKitGTK without DMA-BUF).

<!-- MANUAL ADDITIONS START -->
## App State Storage

There are three distinct categories of app state, each with a designated storage mechanism:

### 1. Credentials
Credentials (e.g. GitHub tokens) live only in **encrypted database columns** (`crypt.Encrypted[T]`). The key that decrypts them, `APP_KEY`, lives in the **system keyring** on the desktop and in the service's environment on the server, never on disk beside the data. Tokens agents and desktop apps present (MCP sign-in) are stored hashed on the server; the desktop keeps its own sign-in to a server it follows in the system keyring, as the bridge does.

### 2. User-Editable Configuration
On the desktop, user preferences and settings MUST be stored in a **TOML config file** at `ConfigDir()/settings.toml` (see `internal/settings/settings.go`). The config directory is resolved via `os.UserConfigDir()` (Go stdlib):
  - Linux: `$XDG_CONFIG_HOME/gitura/` (default `~/.config/gitura/`)
  - macOS: `~/Library/Application Support/gitura/`
  - Windows: `%AppData%\gitura\`

This file is human-readable and may be edited directly by the user. The server build keeps each user's preferences (ignored commenters, keybindings, appearance, toggles) in `users.preferences` instead; `internal/app/prefs.go` is the one seam between the two.

### 3. Non-User-Editable App State
App-managed state not intended for direct user editing MUST be stored through **Laravel models and migrations** (`models/`, `database/migrations/`), portable across SQLite, Postgres and MySQL: the schema builder for tables, raw SQL only where it can't reach, and only SQL every engine runs, branching on `db.From(ctx).Dialect()` where MySQL can't (it has no partial indexes, keeps TEXT columns out of keys, and caps a key at 3072 bytes; the first migration sets the database's collation to `utf8mb4_0900_bin` so strings compare byte for byte, as on the other engines). SQLite is the default; the server may point `DATABASE_URL` at Postgres or MySQL. The desktop's database is `app.sqlite` under `os.UserCacheDir()/gitura/` (note: `os.UserStateDir` is not available in this Go build), which resolves to:
  - Linux: `$XDG_CACHE_HOME/gitura/` (default `~/.cache/gitura/`)
  - macOS: `~/Library/Caches/gitura/`
  - Windows: `%LocalAppData%\gitura\`

## Handling Blockers

When a blocker is encountered during implementation, **do not use workarounds**. Stop and ask the user how to proceed.

Workarounds are prohibited, including but not limited to:

- Using `any` type in TypeScript instead of defining proper types
- Adding `// @ts-ignore`, `// @ts-expect-error`, or `eslint-disable` comments to suppress errors
- Using non-null assertions (`!`) to silence TypeScript nullability errors
- Casting through `as unknown as T` to bypass type safety
- Using `interface{}` or `any` in Go instead of concrete types
- Ignoring errors with `_` in Go (e.g., `result, _ := ...`)
- Trying to work around a missing or incompatible dependency instead of adding/upgrading it
- Hardcoding values that should be retrieved from config, API, or environment
- Duplicating logic to avoid a refactor or a missing abstraction

If you hit a blocker, state clearly what the blocker is and ask the user for a decision before proceeding.

## Documentation Maintenance

After every non-fix code change (new features, refactors, structural changes):

- **README.md**: Evaluate if user-facing content needs updating (features, usage, setup, screenshots).
- **AGENTS.md**: Evaluate if developer-facing content needs updating (project structure, technologies, commands, code style).

Do not update docs for bug fixes unless the fix changes behavior that was previously documented.

## Post-Change Validation

After any code change, run the same checks used by CI before handing off work.

- **Go tests (CI-equivalent)**: `CGO_ENABLED=1 go test -race -count=1 -coverprofile=coverage.out ./internal/... ./tests/... ./database/...`
- **Go tests on MySQL**: set `TEST_DATABASE_URL` to a MySQL server URL whose user can create databases (e.g. `mysql://root:root@127.0.0.1:3306/gitura`); the server build's tests and `internal/testdb` then run on it instead of SQLite. The desktop build's tests stay on SQLite.
- **Go lint (CI-equivalent)**: `CGO_ENABLED=1 GOFLAGS='-tags=dev' golangci-lint run`
- **Server build vet (CI-equivalent)**: `go vet -tags purego,dev ./...`
- **Frontend check (CI-equivalent)**: from `frontend/`, run `bun run typecheck && bun run test && bun run build`

If `golangci-lint` is not installed locally, run:

- `CGO_ENABLED=1 GOFLAGS='-tags=dev' go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run`

If you are in a Nix-enabled environment and validation/build commands fail due to missing system dependencies (e.g., GTK4/WebKitGTK 6.0/libsecret), run the commands inside the repo `shell.nix` environment, which provides them along with a `wails3` wrapper for the pinned CLI:

- `nix-shell --run "<your command>"`
<!-- MANUAL ADDITIONS END -->
