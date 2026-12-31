# gitura Development Guidelines

## Technologies

- **Language**: Go 1.27+; the Go module is `app`, as Laravel Go requires
- **Backend**: Laravel Go (`go.laravel.com`, beta 0.x: pin the version, budget upgrades). One `http.Handler` serves both builds: `gitura serve` (the server build, many GitHub users in browser tabs) and the desktop window, which hands `/ui/*` to the same handler in-process
- **UI Framework**: Wails v3.1 (WebView-based desktop app; GTK4 + WebKitGTK 6.0 on Linux). The `wails3` CLI is a Go tool dependency in `go.mod` (the Nix shell wraps it; elsewhere `go install tool` puts it on `PATH`); builds run through `Taskfile.yml`, `build/**/Taskfile.yml` and `build/config.yml`. The server build is the same binary built with `-tags purego` (which keeps Wails' GTK/WebKit code out) and run as `gitura serve`: Laravel serves `frontend/dist` and the JSON routes to browser tabs, with no Wails runtime in the tab
- **Frontend**: Vue 3 + TypeScript 6, built and tested with Vite+ (`vite-plus`: Vite, Vitest, Oxlint); runtime from `@wailsio/runtime`. TypeScript stays on 6.x because vue-tsc cannot run on TypeScript 7 yet
- **Component Library**: shadcn-vue + Tailwind CSS v4; icons from `@lucide/vue`
- **GitHub API Client**: `github.com/google/go-github/v93`
- **Auth**: desktop, GitHub OAuth 2.0 Device Flow; server, an OAuth App's web flow with the `repo` scope through Laravel's social login
- **Frontend types**: `tygo` generates `frontend/src/types/model.ts` from `internal/model` (`just types`)
- **Testing**: `go test` + `testify`; `httptest` for HTTP fixture recording
- **Linting**: `golangci-lint` with `.golangci.yml`; the frontend, Oxlint (`bun run lint`, rules in `frontend/vite.config.ts`) and knip (`bun run knip`). `bun install` installs a pre-commit hook that runs Oxlint on staged `.ts`/`.vue` files and `gofmt -l` on staged `.go` files

## Project Structure

See the tree in README.md. [`docs/architecture.md`](docs/architecture.md) explains how the desktop, server and bridge builds, the agent features, the remote bridge and a followed server fit together; read the section you touch before changing one of those flows. Frontend conventions are in [`frontend/AGENTS.md`](frontend/AGENTS.md); read it before editing anything under `frontend/`.

- Root holds Laravel Go's stock tree (`bootstrap/`, `routes/`, `handlers/`, `models/`, `database/migrations/`, `services/`, `commands/`, `tests/`), where its `make:*` generators write, and what other tooling requires there: `main.go` and `assets*.go` (`//go:embed` cannot reach parent directories, so they must sit beside `frontend/dist` and `build/`), `Taskfile.yml`, `go.mod`, `tygo.yaml`, release-please, Nix, lint and just configs.
- `skills/` holds the agent skills other projects install. Keep `skills/gitura-guided-review` in step with the MCP tools and the tour format in `internal/guide`, `skills/gitura-grill` with the grill MCP tools and validation in `internal/grill`, `skills/gitura-review-replies` with the tools in `internal/prtools`, and `skills/gitura-inbox` with the inbox MCP tools, CLI, item validation and response message in `internal/inbox`.
- `landing/` is a submodule of the website repo (gitura-app.github.io); only the server build embeds its `index.html`.
- `press/` holds the media kit and the sources of the promo videos (recorded with the `demo-videos` skill; `just demo-server` runs the app in a browser tab for it). For screenshots of signed-in pages, run `just demo-server` and open `http://localhost:9311/auth/dev/login`, which signs the tab in as a test user without GitHub; the route exists only in a `dev`-tagged build with `APP_ENV=local`.
- Keep `mcp.go` and `inbox.go` free of Wails and the desktop database: the `bridge` build compiles them with `CGO_ENABLED=0`.
- The frontend reaches the backend through JSON routes under `/ui` (`routes/`, one file per feature; handlers in `handlers/<feature>/` call the signed-in user's `*app.App` via `ui.Workspace(r)` and answer errors with `ui.Fail`, which maps the `validation:`/`notfound:`/`conflict:`/`auth:`/`github:` prefixes to statuses), from typed clients in `frontend/src/api/` named like the methods they call. Wails bindings remain only for what needs the desktop: dialogs, windows, local repositories, runs, launch, the device flow and the server link. A route that reads local files or runs commands is registered only on the desktop (`spa == nil` in `routes.Web`): the server build never touches its own disk or runs anything for a user.
- The PR review engine is `internal/review`: `App.Reviews()` holds a `review.Session` per pull request, and one for the local checkout, each with its files, threads and pending review. Reach a pull request's only through `Sessions.With`, naming it; never keep "the current PR" anywhere. A Session loads itself on first use: start a method that needs the PR with `lockLoaded` (file and draft state, guarded by `prMu`) or `ensureLoaded` (the conversation, guarded by `dataMu`, which is never held during a request), and change the conversation through `editData`. After a write to GitHub call `s.changed()`, so other tabs hear of it. It gets what it needs from `App` through `review.Deps`, so it never imports `internal/app`. Merge and submit take the head the user looked at from the client, never the loaded one.
- An agent never writes to GitHub: `internal/prtools` reads pull requests and stores reply proposals, and only a user's call posts one. List a new tool that reads GitHub in `prtools.Tools`, which is what sign-ins without the `pull_requests` scope are refused.
- `gitura embed` serves the desktop's routes to a browser page: `serverBuild()` is true there, and `embedded()` (`lib/platform/embedded.ts`) tells it from the server build. Check it before showing anything about accounts, agents' sign-ins or web push.
- Live updates: subscribe with `onEvent(name, fn)` (`lib/platform/events.ts`), never `Events.On`; on the Go side every event goes through `a.emit`.
- `Desktop` (`internal/app/desktop.go`) is the only Wails service, and Wails binds every exported method on it: it exports only what the desktop window calls (through `desktop()` in `lib/platform/desktop.ts`), each forwarding to `App`, plus the `ServiceStartup` hook. It holds `App` in a field, never embedded, so `App`'s exported methods stay Go API for handlers. Give a new desktop-only binding a forwarding method on `Desktop`.
- Backend→frontend events are registered with typed payloads via `application.RegisterEvent` in `internal/app/app.go`; register any new event there.
- Generated bindings live in `frontend/src/bindings/` (committed, do not edit); regenerate with `just bindings` after changing a bound method or its types.
- Give a new agent action worth a notification an `OnNotice` call in its store, not in its MCP tool, so every caller hits it; `internal/app/notify.go` gates each kind on its `notify_<kind>` toggle.
- Users' data (server build): every store is scoped to one user ID and every table has a `user_id` owner. Give every new table's `user_id` `Constrained().CascadeOnDelete()` (`TestDeleteAccount_*` checks every table), and prove in `tests/feature` that a second user can't reach the first user's rows.
- Check a new quota (`agentstore.Limits`) in its store's create path, so routes and MCP both hit it. List a new console command in `commands.All`, and schedule it in `commands.Schedule`.
- A push subscription belongs to the account that turned it on; it is never moved to another.
- `guide.ParseTour`/`NormalizeTour` is the one validator for MCP input and shared tour files; `checkLoad` (`internal/guide/mcp.go`) adds the reading limit on stops an agent writes inline, which the `gitura-guided-review` skill states too. Give a new store's tables to `agentstore.FollowTables`, the shared poller, rather than writing another. Reply commands run through `runner.RunArgv` (argv, no shell).
- Server-build MCP refuses `reply_command`, `html_path` and `tour_path` in `internal/app/mcp_remote.go`; refuse any new parameter that reads a file or runs a command there too, and keep `remote.localFiles` (which the bridge inlines) in step with such parameters.
- A route added to `agentRoutes` (`routes/inbox.go`) must work on both builds: the desktop forwards it to the server's `/api` while the app follows a server. Bindings that read a review or grill outside those routes ask the server through `a.server()` (`GetGuide`, `ExportGuide`, `createImported`, `grillDocPath`); give a new one the same branch. Add a new event of the inbox, guide or grill features to `relayed`, so a following app passes it on.
- Scopes never cross: `handlers/mcp`'s `verify` takes only `mcp` tokens, and `/api` (`oauth.AppUser`) only `app` ones, so an agent can't answer its own questions.
- Go test fixtures go in the package's `testdata/`.

## Skills

Project skills live in `.agents/skills/` (`.claude/skills` links there). For backend work, load `writing-laravel-go-apps` first: it finds the framework docs that match the pinned version, and the other Laravel Go skills cover models and migrations, validation, auth, queues, testing and upgrades. The Laravel Go skills come from the `laravel/go` skeleton at the pinned version; refresh them from its matching tag when upgrading. Two of its skills are left out: `inertia-frontend`, because the frontend is Vue in `frontend/`, not Inertia, and `ai-sdk`, because the app calls no AI models.

## Commands

`just --list` lists the recipes; `just check` runs what CI runs. Frontend commands use Bun (`bun run …`), never npm: the workspace is Bun-managed. Beyond the recipes:

```bash
# Serve the server build on 127.0.0.1:8000, or run a Laravel command (make:migration, route:list, migrate)
go run -tags purego . serve
```

## Releases

release-please bumps the major version for a breaking commit (`type!:` or a `BREAKING CHANGE:` footer), and we don't want that. Give every breaking commit a `Release-As: X.Y.0` footer naming the next minor version (the manifest's version with the minor bumped), so the change still lands under "⚠ BREAKING CHANGES" but ships as a minor release. PRs merge with merge commits, which keep the footer; a squash merge would lose it.

## Code Style

Go: Follow idiomatic Go conventions enforced by `gofmt`, `golint`, `go vet`.
- Every exported symbol MUST have a doc comment
- Cyclomatic complexity per function MUST NOT exceed 10
- Test names MUST follow `TestFunctionName_Scenario_ExpectedOutcome`
- Package boundaries are enforced by `depguard` in `.golangci.yml`, test names by `internal/conventions` (exactly three parts; put table cases in `t.Run` names)

Frontend: see [`frontend/AGENTS.md`](frontend/AGENTS.md).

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

## Keeping the Code Tidy

- Comments carry only a non-obvious why: a constraint, gotcha or workaround. Don't narrate the code or the change ("moved", "now", "fixed"), and state the reason rather than pointing at a spec or design doc.
- Never edit generated code by hand (`frontend/src/bindings/`, `frontend/src/types/model.ts`): change the Go side and run `just bindings` or `just types`. CI fails when either is stale.
- When a file passes about 750 lines, split it along its seams instead of adding to it.
- Keep a PR to one change and under 100 files, since CodeRabbit skips larger ones; stack follow-ups instead.
- A rule worth keeping belongs in a check, not only here: `.golangci.yml`, the frontend lint config, a spec, or `greptile.json`'s review rules. Add it there when you add it here.
- Claude Code runs `.claude/hooks/edit-guard.sh` on every edit: it refuses edits to generated code, formats Go files and lints frontend files.

## Documentation Maintenance

After every non-fix code change (new features, refactors, structural changes):

- **README.md**: Evaluate if user-facing content needs updating (features, usage, setup, screenshots).
- **AGENTS.md** and **frontend/AGENTS.md**: Evaluate if developer-facing content needs updating (project structure, technologies, commands, code style).
- **docs/architecture.md**: Evaluate if a flow it describes changed.

Do not update docs for bug fixes unless the fix changes behavior that was previously documented.

## Post-Change Validation

After any code change, run `just check`, the checks CI runs, before handing off work.

- **Go tests on MySQL**: set `TEST_DATABASE_URL` to a MySQL server URL whose user can create databases (e.g. `mysql://root:root@127.0.0.1:3306/gitura`); the server build's tests and `internal/testdb` then run on it instead of SQLite. The desktop build's tests stay on SQLite.
- Without `golangci-lint` installed, run the lint step as `CGO_ENABLED=1 GOFLAGS='-tags=dev' go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest run`.
- In a Nix-enabled environment, when a command fails on missing system dependencies (GTK4, WebKitGTK 6.0) or tools, run it inside the repo's `shell.nix`, which provides them along with `just` and a `wails3` wrapper for the pinned CLI: `nix-shell --run "<your command>"`.
<!-- MANUAL ADDITIONS END -->
