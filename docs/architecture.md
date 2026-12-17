# Architecture

How gitura's builds, agent features and servers fit together. The repository layout is in the README's project tree; the rules to follow when changing these parts are in `AGENTS.md`.

## Builds and entry points

One Go module (`app`) builds three binaries:

- **Desktop**: the default build. A Wails window whose asset handler is the Laravel Go application's `http.Handler`, served in-process.
- **Server**: the same binary built with `-tags purego`, which keeps Wails' GTK/WebKit code out, and run as `gitura serve`. Laravel serves `frontend/dist` and the JSON routes to browser tabs for many GitHub users; a tab has no Wails runtime.
- **Bridge**: `-tags bridge`, built with `CGO_ENABLED=0` as the flake's headless `bridge` package. It links no Wails or GTK and embeds neither the frontend nor the landing page.

`main.go` hands Laravel commands (`serve`, `migrate`, anything with a `:`) to `laravel.Run(bootstrap.Options(...))`. It runs `gitura mcp`, `gitura inbox`, `gitura connect` and `gitura disconnect` before Wails starts, and otherwise opens the window with `bootstrap.NewDesktop`, whose database, `APP_KEY` (in the keyring) and local-user guard live in `bootstrap/`. Under `-tags bridge`, `bridge.go` replaces `main.go` and runs only `gitura mcp [login] --server` (`mcp.go`) and `gitura inbox --server` (`inbox.go`), the two files every build shares.

`landing/` is a submodule of the website repository (gitura-app.github.io). Only the server build embeds its `index.html` (`landing_server.go`) and shows it to guests at `/` (`routes.Web`), with `data-server` on `<html>` to swap its downloads for sign-in (`.server-only`/`.desktop-only`) and its media pointed at the website.

## Frontend and backend

The frontend reaches the backend through JSON routes under `/ui` (`routes/`, one file per feature), from typed clients in `frontend/src/api/`. Handlers in `handlers/<feature>/` call the signed-in user's `*app.App` through `ui.Workspace(r)` and answer errors with `ui.Fail`, which maps the `validation:`/`notfound:`/`conflict:`/`auth:`/`github:` prefixes to statuses. The PR review routes reach `App.Review()`, the user's `review.Session` (`internal/review`), which holds the loaded PR or local checkout with its files, threads and pending review. Routes that read local files or run commands exist only on the desktop (`spa == nil` in `routes.Web`), so the server build never touches its own disk or runs anything for a user.

Live updates reach the frontend through `onEvent` (`lib/platform/events.ts`): Wails events in the window, and the user's event stream (`/ui/events`, fed by `internal/live`) in a server build's tab. On the Go side every event goes through `a.emit`.

In a server build's tab `serverBuild()` (`lib/platform/serverBuild.ts`) is true. It is read from `/ui/build` once before mount, so it is synchronous.

## The server build

The server keeps one `*app.App` per user (`services/services.go`, `app.ForUser`). Every store is scoped to one user ID and every table has a `user_id` owner, whose cascade deletes a user's rows with the user.

Open sign-up guards apply only to the server build and are zero on the desktop. `services.Guards` reads them from `GITURA_*` env vars in `services/services.go`. Rate limits and `last_seen_at` are middleware in `handlers/account`. Quotas are `agentstore.Limits` on each store (its `Limits` field, set by `app.ForUser`), checked in the stores' create paths, so routes and MCP both hit them. The waitlist, admit and idle-deletion commands live in `models/account.go` and `commands/` (listed in `commands.All`, scheduled in `commands.Schedule`).

Web push: `services.WebPush` holds the `GITURA_VAPID_*` keys. When they are set, `perUser.For` sets each `*app.App`'s `Push` to `push.Send` (`internal/push`), run in a goroutine. Browsers subscribe through `/ui/push` (`handlers/push`, rows in `push_subscriptions`, `models/push.go`); `vapid:keys` prints a key pair. A subscription belongs to the account that turned it on: signing out unsubscribes the browser, and a browser holding another account's subscription drops it at sign-in.

## Agent features

Guided reviews, design grills and the inbox share one MCP server. The main window serves it on a Unix socket (`agentsock.SocketPath`), and `gitura mcp` is the stdio bridge agents run. With no app listening on the socket, `gitura mcp` serves all three tool sets in-process over SQLite (`internal/app/mcp_local.go`), so posting never opens a window; starting a review or grill there launches the app with `--open-guide` or `--open-grill`. MCP tools and the frontend reach each feature through the same store, and `agentstore.FollowTables` is the shared poller that reports other processes' writes to a store.

- **Guided reviews** (`internal/guide`): the `tour.json` format and its validation (`ParseTour`/`NormalizeTour`, the one validator for MCP input and shared files), the SQLite store with its per-review event log, and the MCP server. `guide.Store` emits `guide:updated` on every change.
- **Design grills** (`internal/grill`): question and answer validation (`question.go`), the store with its per-grill event log (agent side in `agent.go`, user side in `user.go`), and the MCP tools, which `grill.MCPTools` adds to the guide MCP server through `guide.MCPTools`. `grill.Store` emits `grill:updated`; an agent's `start_grill` emits `grill:open`.
- **Inbox** (`internal/inbox`): item validation and the response `Message` (`post.go`), the store with its event log (`store.go`), the MCP tools (`inbox.MCPTools`, added through `guide.MCPTools`), and the `gitura inbox` command (`cli.go`). The command works straight against the database through `inbox.Local`, or with `--server`/`GITURA_SERVER` against a server through `remote.Inbox`. `inbox.Store` emits `inbox:updated` and follows other processes' writes with `agentstore.FollowTables`. A response's reply command runs through `runner.RunArgv` (argv, no shell, message on stdin) in `internal/app/inbox.go`, as a run in the run panel.

## Notifications

The inbox, guide and grill stores call `OnNotice` with a `model.Notice` when an agent posts an item, starts a review, adds stops, starts a grill, asks questions or replies. An inbox store following another process's writes reports posts from its poll instead, so `gitura inbox post` from a script is caught too. Runs call `a.runNotice`.

`internal/app/notify.go` gates each kind on its `notify_<kind>` toggle, on unless set off. The desktop shows a Wails notification from the window serving agents only, unless that window is focused, and a click queues a launch. The server build emits `notice` on the user's event stream, which a desktop following it shows under its own toggles, and sends web push through `App.Push`.

## MCP on the server build and the remote bridge

`routes/mcp.go` mounts the go-sdk streamable HTTP handler (stateless) at `/mcp` (`handlers/mcp`) as a `Bare` route, beside MCP sign-in (`handlers/oauth`: metadata, dynamic client registration, the consent page in the web group, token and revocation; clients, codes and token hashes in `models/oauth.go`). A bearer token resolves to its user, whose `*app.App` serves `app.AgentServer`: the same tools as the desktop socket, with `reply_command`, `html_path` and `tour_path` refused (`internal/app/mcp_remote.go`), since the server never reads its own disk or runs commands for a user.

`gitura mcp --server <url>` is the remote bridge in `internal/remote`. It re-serves the server's tools on stdio, signs in through the browser, and keeps the token in the keyring (`keyring.ServerSignIn`), or in a file under the state directory when no Secret Service is reachable, `--sign-in-file` is given or that server's file already exists (`keyring.SignInStore`; `gitura mcp login` signs in from a headless terminal). It inlines the files `html_path`/`tour_path` name (`remote.localFiles`). A refresh rotates both tokens, so `signIn` re-reads the stored sign-in under `sign-in.lock` before each use rather than trusting its own copy.

Bridge replies keep reply commands on the agent's machine:

1. The bridge strips a post's `reply_command`, keeps it under `$XDG_STATE_HOME/gitura/bridge/` (`internal/remote/replies.go`), and sends `bridge_reply: true`.
2. The server's `bridgeReply` middleware turns that into the item's `reply_client`/`reply_host` (the token's OAuth client).
3. `Store.Respond` queues such items' responses in `inbox_replies`.
4. The bridge long-polls them at `/mcp/replies` (`handlers/mcp/replies.go`), marks each started (`/mcp/replies/start`, `Store.StartReply`), runs it, and POSTs the result back (`Store.FinishReply`).

Stop in the tab (`Store.StopReplies`) deletes a queued reply or flags a running one, which the next poll hands the bridge. Only the bridge holding `poll.lock` in that directory runs replies; it starts with `?all=1` to settle runs a dead bridge left, and a journal per reply keeps one from running twice.

`gitura inbox --server` (`remote.Inbox`) is not a bridge but shares one's sign-in and reply state: it calls the server's inbox tools, strips and keeps `reply_command` the same way, and leaves running it to the host's bridge.

## A desktop following a server

Settings → Server (`ConnectServer`/`DisconnectServer`/`GetServerLink` in `internal/app/desktop_server_link.go`) signs the app in to a gitura server with an OAuth sign-in of scope `app` (`models.ScopeApp`; agents' sign-ins are `mcp`), saves the server's address as `server` in `settings.toml`, and keeps the token in the keyring under the server's `/api` (`remote.Server`, `internal/remote/server.go`). `gitura connect [--callback-port N] <url>` and `gitura disconnect` do the same through `app.LinkServer`/`app.UnlinkServer`, which a running app picks up at its next start.

Connecting also signs in the bridge on that machine without a second consent: `Server.SignInBridge` trades the app's access token at `/oauth/token` (RFC 8693 token exchange, `models.ExchangeAppToken`; only an `app` token can be traded, and only for an `mcp` sign-in) and saves the result where `gitura mcp` keeps its sign-in. Disconnecting revokes both, keeping the bridge's client ID so replies queued for it still reach it after a later sign-in.

Scopes never cross: `handlers/mcp`'s `verify` takes only `mcp` tokens, and the server build's `/api` routes (`routes/api.go`, guarded by `oauth.AppUser`) only `app` ones, so an agent can't answer its own questions. `/api` serves `agentRoutes` (the inbox, guide and grill routes, `routes/inbox.go`) and `/events`. The desktop registers the same `agentRoutes` under `/ui` behind `ui.FollowServer`, which forwards them to `/api` while the app follows a server (`app.ServerForward`). What lives outside those routes asks the server through `a.server()`.

The app reads the server's `/api/events` and passes `inbox:updated`, `guide:updated`, `grill:updated`, `guide:open` and `grill:open` on through `a.emit` (`relayed`). Without `--server`, `gitura mcp` and `gitura inbox` use the `server` setting, and the bridge starts the app (`launchApp`, nil in the `bridge` build) after `start_review`/`start_grill` when the app follows that server and isn't running.
