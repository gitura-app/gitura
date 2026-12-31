<div align="center">

<img src="frontend/src/assets/images/logo.svg" alt="" width="96" height="96">

# gitura

**Review GitHub pull requests from a native desktop app.**

Load a PR, walk its review comments one by one, reply, resolve, commit suggestions,
and hand a comment straight to your coding agent — without a browser tab in sight.

[![CI](https://github.com/gitura-app/gitura/actions/workflows/ci.yml/badge.svg)](https://github.com/gitura-app/gitura/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/gitura-app/gitura)](https://github.com/gitura-app/gitura/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](#license)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![Wails](https://img.shields.io/badge/Wails-v3-DF0000)](https://v3.wails.io)

<img src="press/screenshots/guided-review-dark.png" alt="An agent-guided review in gitura: the agent's notes and answer beside the side-by-side diff" width="900">

</div>

## Screenshots

| Pull requests | Files |
| ------------- | ------------- |
| ![Pull request list as a tree of stacked PRs](press/screenshots/stack-tree-dark.png) | ![Side-by-side diff with connectors](press/screenshots/review-dark.png) |
| Filter by involvement, repository, organisation, author, or date, and nest stacked PRs as a tree | Split diff with syntax highlighting, connectors between changed blocks, and changed words marked |

| Conversation | Run a comment |
| ------------ | ------------- |
| ![One review thread with its diff hunk and replies](press/screenshots/conversation-dark.png) | ![A review comment run through Claude Code](press/screenshots/run-comment-dark.png) |
| Step through review threads one at a time, each with its diff hunk and replies | Pipe a comment into your coding agent and watch its output |

| Settings | Light theme |
| -------- | ----------- |
| ![Settings](press/screenshots/settings-dark.png) | ![Light theme](press/screenshots/review-light.png) |
| Theme, fonts and text size, review and file-list preferences, PR list defaults, ignored commenters, PRs and repos, CLI commands to run on a comment, and keybindings | Dark, light, and system themes |

More screenshots, the demo video and feature clips are in the [media kit](press/README.md) and on [the website](https://gitura-app.github.io).

## A word about AI

> This is not AI slop, I promise.
>
> …Who am I kidding. It's AI slop. But that doesn't make it any worse, as long as…

…someone who knows what they're doing is holding the leash. Most of gitura's code
was typed by coding agents, but every line of it was argued
with, reverted, re-prompted and nitpicked by someone with [X] years of shipping
software and far too many opinions about diff connectors, easing curves and how wide
a gutter should be. The agents did the typing. I did the deciding: the architecture,
the taste, and a lot of "no, that looks awful, try again."

I also use it every day at work to review real pull requests, so when something
breaks I'm the first to know, usually mid-review and usually out loud. Over [Y]
commits in, it's the review tool I wanted and couldn't find.

Found some slop anyway? Open an issue. My agent will fix it, and I'll review the fix
in gitura, obviously.

<sub>The `[X]` and `[Y]` placeholders are deliberate. Satire, not slop. Mostly.</sub>

## Features

- **Pull request list** — everything you author, are assigned, or are asked to review, filtered by repository, organisation, author, or last-updated date, as a flat list or as a tree that nests each stacked PR under the PR whose branch it is based on
- **Quick open** — Ctrl+K (rebind it in Settings → Keybindings) or the search button on the rail opens any PR: filter your open PRs, search all of GitHub (qualifiers like `repo:` and `is:merged` work), or type a number, `owner/repo#123` or a PR URL
- **Side rail and title strip** — a frameless window with a slim rail for the PR list, Overview, Conversation and Files views (badged with open reviews, unresolved threads and unviewed files), and a title strip with the PR's state, Refresh and Open on GitHub; on Linux its window buttons follow the window manager's button layout, so a WM that asks for none gets none
- **Overview** — base ← head branches (click either to copy it), description, labels, general comments and reviews; reviews with open threads come first. Switch to Timeline to see commits, reviews, comments and thread replies in the order they happened, with resolved and outdated threads marked
- **Conversation view** — step through review comments one at a time with diff hunk context and thread replies; on an outdated thread, switch to the code as it is now at the PR head
- **Files view** — JetBrains-style side-by-side diff with curved connectors mapping each changed block, and the words that changed marked within similar lines; added and deleted files open as a single full-width panel, and moved or renamed files say so
- **Submodule changes** — a bumped submodule's own changed files are listed in Files under a group of their own, with its commit range and a warning when the bump moves backwards; in a PR, on submit you pick per submodule whether its comments go to the submodule's open PR as a review or as single comments, or into your review's text (where they always go when it has none); Viewed marks go to that PR when it has one, else stay in gitura. When a change turns a folder into a submodule, a path in both is listed twice, each row with its own diff, comments and Viewed mark
- **Viewed files** — tick files as viewed (synced with GitHub), jump to the next one, and hide viewed or test files from the list
- **Diff view options** — show or hide inline comments and toggle line wrapping; collapse the strip of comments outside the visible diff to make more room for code. Outdated threads start collapsed and show only the last four lines of context when expanded; Conversation keeps the full hunk. Vue and Svelte files are highlighted per template, script and style block
- **GitHub-flavoured comments** — alerts, tables, Mermaid diagrams, `<picture>` images, and task lists you can tick straight from the app
- **Review in the diff** — click or drag line numbers (Shift+click extends) to comment on either side, or use the file header's comment button to comment on the whole file; threads, pending drafts, replies and resolve/unresolve sit inline under their lines
- **Batch reviews** — draft comments, then submit them together as comment, approval, or changes requested (approve and request changes are off on your own PRs)
- **Reply, resolve, unresolve** — posted straight to GitHub with optimistic UI updates
- **Commit suggestions** — accept a GitHub suggestion block and commit it to the PR branch
- **Run commands** — pipe a comment into any CLI (e.g. an `opencode` agent) from the comment itself and watch its output stream live in the run panel. Compose commands in Settings → Commands with placeholders for the comment text, PR number, title, branches, author, comment author, file and line, or start from a T3 Code template that fixes or evaluates the comment
- **Ignored commenters** — filter out CI bot noise by username
- **Ignored PRs and repos** — hide a pull request or a whole repository from the PR list from its row; Settings → Pull request list shows them back
- **Refresh** — Ctrl+R (rebind it in Settings → Keybindings) refreshes the page you're on and keeps what you were writing
- **Review shortcuts** — in Files, `n`/`p` jump to the next or previous change and carry on into the next or previous file, and `v` marks the file viewed; in Conversation, `n`/`p` step through the comments of a thread and on to the next or previous one, `r` jumps to the reply box (`Ctrl+Enter` sends it) and `e` resolves or unresolves the thread; `Ctrl+Shift+M` opens the merge menu
- **Configurable shortcuts** — rebind or remove the keys that move between files, changes, threads and comments, mark a file viewed, reply to or resolve a thread, open the merge menu or a PR, refresh the page and move around in Settings → Keybindings. Each takes a single key, one held with Ctrl, Alt or Meta, or several in a row like `g g`
- **Vim keys** — `j`/`k` move through rows or scroll, `h`/`l` go left and right, `gg`/`G` jump to the first or last row, `Ctrl+D`/`Ctrl+U` scroll half a page, `Ctrl+H`/`Ctrl+L` switch panes, `gt`/`gT` switch review views, `/` opens a PR, `q` goes back to the list and `Esc` leaves a text field; a number first repeats a move, so `3j` goes down three rows and `2]` two files
- **Preferences in one place** — theme, line wrapping, hiding viewed or test files, and the PR list's default filters live in Settings and `settings.toml`; the quick toggles in the app use the same values. Settings → Review → Leave the review after merging goes back to the PR list once you merge from the review (a `--focus` window closes instead)
- **Open a PR from the command line** — `gitura 123` or `gitura my-branch` opens that PR straight away; the repository comes from the current directory's `origin` remote, or pass `--repo owner/repo`. A running window is reused unless you pass `--new-window`. `--focus` opens it in its own window with only that review: no PR list, nothing to navigate away to, and the main window is left alone. `gitura --local [path]` reviews the local changes of a checkout instead (default: the current directory), and `gitura --tour file.json` opens a shared guided review
- **Guided reviews** — an AI agent (or a `tour.json` someone shared) walks you through several PRs and local changes, across repositories, in the order it sets: at each stop you see its notes and questions and the diff at the lines that matter, record a verdict and comment, and can ask the agent why. The summary can post each PR's verdict to GitHub, and the agent gets your verdicts back. See [Agent-guided reviews](#agent-guided-reviews)
- **Grills**: an AI agent interviews you about a plan, a decision, an idea or a design before anyone acts on it. Its questions come in rounds, each with lettered options rated on a few axes and the agent's recommendation; you answer in any order, ask the agent about any question, compare the options' pros and cons, and send your answers in batches. The agent can draw a prototype or diagram of the topic as it stands, and writes what you decided to a doc at the end. Based on Jason Ku's [grill-with-ui](https://github.com/jasonku09/grill-with-ui). See [Grills](#grills)
- **Reply proposals** — an agent that worked through a pull request's review comments proposes a reply to each. You see it under its thread and post it, edited or not, or discard it; nothing reaches GitHub until you do. See [Pull requests for agents](#pull-requests-for-agents)
- **Checks**: Overview lists every check of a pull request, failed ones first, then running, passed and skipped, each linking to its run; the icon beside the title opens the same list from any view
- **Stacked pull requests** — a badge by the title shows a pull request's place in its GitHub stack and opens the others; merging it takes the open ones below it along, which the confirmation lists first
- **Live pull requests** — an open pull request picks up new comments, checks, pushes and merges within a minute, and says so instead of changing the diff while you read it
- **Inbox** — agents and scripts that run without you, like a scheduled support sweep, post the decisions they need: the context, a draft, and buttons such as Send or Make it shorter. Answer with a click or a reply, and gitura runs the command the item names to hand your answer back. The agent can reply in turn, and the item keeps the whole conversation. Posting never opens a window; items wait until you open gitura. While the desktop app runs, its tray icon shows how many are open, and clicking it opens the inbox. Turn on Settings → Window → Close to tray to keep gitura running there when you close the window. See [Inbox](#inbox)
- **Server build** — host gitura for many GitHub users in browser tabs, with agents reaching it at `/mcp`. On a phone the tab gets a bottom tab bar and shows one pane at a time, and the browser can install it as an app. See [Server build](#server-build)
- **Dark, light, and system themes**
- **Notifications** — native desktop notifications when an agent posts to your inbox, starts a guided review, adds stops, asks grill questions, replies or proposes review replies, and when a command run finishes; the server build sends web push to each browser you turn it on in for your account (Settings → Notifications, where each kind can be switched off), and signing out turns it off on that browser
- **Readable type** — Inter and JetBrains Mono by default; switch to Atkinson Hyperlegible or system fonts and scale the text size in Settings

## Agent-guided reviews

gitura is an MCP server for agents. Add it to your agent with the command `gitura mcp`, which speaks MCP on stdio and relays to the running gitura. With none running it serves agents itself, and starts gitura only to show a review or grill. When the app [follows a gitura server](#desktop-app-on-a-server), `gitura mcp` relays to that server instead. For Claude Code:

```sh
claude mcp add gitura -- gitura mcp
```

or in an MCP config file:

```json
{ "mcpServers": { "gitura": { "command": "gitura", "args": ["mcp"] } } }
```

To teach an agent in any project how to build a good review (merge order, hotspots, review questions) and keep the review going, install the [`gitura-guided-review`](skills/gitura-guided-review/SKILL.md) skill: copy `skills/gitura-guided-review/` into `~/.claude/skills/`, or into a project's `.claude/skills/`. Then ask the agent to walk you through a set of PRs. It calls `start_review` with the stops in order, `wait_for_events` to see your verdicts and questions, `send_message` to answer, and `add_stops` when something else needs a look; `get_review` and `list_reviews` let it pick a review back up. To keep each stop to one decision, gitura refuses a stop an agent passes to `start_review` or `add_stops` that shows more than 100 words of notes and questions, or asks more than 3 questions; the agent folds supporting detail, which you open when you want it. Tour files open as they were written. A running gitura serves agents from its main window only, on a socket in a directory only you can open.

### Grills

A grill runs over the same `gitura mcp` server. Install the [`gitura-grill`](skills/gitura-grill/SKILL.md) skill the same way (copy `skills/gitura-grill/` into `~/.claude/skills/` or a project's `.claude/skills/`), then ask the agent to grill you about a plan, a decision, an idea or a design. The skill was called `gitura-design-grill` before; delete that copy when you install this one. It calls `start_grill` with the first round of questions, which opens it in gitura's **Grills** page, and `wait_for_grill_events` for your sends; `update_grill` brings replies and the next round, `set_visual` the prototype or diagram, and `finish_grill` the doc. `get_grill` and `list_grills` let it pick a grill back up, including what you sent while no agent was listening. The skill adapts Jason Ku's [grill-with-ui](https://github.com/jasonku09/grill-with-ui) (MIT).

### Pull requests for agents

Over the same `gitura mcp` server an agent can read the pull requests you can, and propose replies to their review threads:

| Tool | Does |
| --- | --- |
| `get_pull_request` | State, description, checks, reviews and general comments, by `owner/repo#123`, URL, or repository and branch |
| `list_review_threads` | The unresolved conversations with their comments, file, line and diff hunk |
| `propose_replies` | A reply per thread, with a note for you and whether to resolve it |
| `list_reply_proposals`, `withdraw_reply_proposal` | What it proposed, and taking one back |
| `wait_for_reply_events` | What became of them: posted (with the text you sent), discarded, or failed |

The agent can't post, resolve, merge or push through gitura. Each proposal shows under its thread, where you post it, edit it first, or discard it. If GitHub's answer to a post is lost, the next try looks for the reply before sending it again. Install the [`gitura-review-replies`](skills/gitura-review-replies/SKILL.md) skill to have an agent work through a pull request's comments this way.

A gitura server must be as new as the app or bridge that uses it, so upgrade it first. An agent on it needs a sign-in made since this feature: its consent page says it can read your pull requests, private ones included. Sign older ones out under Settings → **Agents** (or disconnect and connect the desktop app) and sign in again.

### Sharing a tour

**Save tour…** in a review's menu writes it as a `tour.json` file, optionally with your verdicts, comments and conversation. Open one with **Open tour…** on the Guided reviews page or `gitura --tour file.json`. A stop on local changes names its repository, so it finds your own checkout of it, or asks you to pick one.

```json
{
  "version": 1,
  "title": "Billing stack",
  "intro_md": "Merge order: #12 then #13. `make test` already fails on main in `TestFlaky`.",
  "outro_md": "- [ ] Run the migration on staging",
  "stops": [
    {
      "id": "api",
      "title": "Add the invoices endpoint",
      "group": "Backend",
      "risk": "high",
      "pr": "acme/api#12",
      "focus": [{ "path": "internal/invoices/handler.go", "start_line": 40, "end_line": 88 }],
      "notes_md": "Adds pagination; covered by `TestListInvoices`.",
      "questions": ["Is the cursor stable when invoices share a timestamp?"]
    },
    {
      "id": "web",
      "title": "Show invoices",
      "group": "Frontend",
      "local": { "repo": "acme/web", "base": "merge-base" }
    }
  ]
}
```

Each stop has exactly one of `pr` (`owner/repo#N` or a PR URL) and `local` (`repo` as `owner/repo` and/or an absolute `path`, with `base` `merge-base` or `HEAD`). `focus` sides are `RIGHT` (new file, default) or `LEFT`; `risk` is `low`, `medium` or `high`.

### Inbox

The inbox is for agents you aren't watching. Install the [`gitura-inbox`](skills/gitura-inbox/SKILL.md) skill the same way (copy `skills/gitura-inbox/` into `~/.claude/skills/` or a project's `.claude/skills/`) in the project a scheduled or unattended agent runs in. It posts an item with `post_inbox_item` over `gitura mcp`, or from any script with the CLI:

```sh
gitura inbox post < item.json                 # prints the item's id
gitura inbox reply <id|key> < message.json   # answers your response, under it
gitura inbox close <id|key> [--note text]
gitura inbox list [--json] [--status open|actioned|done] [--source name] [--repo owner/repo]
```

The CLI works on the desktop app's database, or on the server the app [follows](#desktop-app-on-a-server). To post to a [gitura server](#server-build) instead, add `--server <url>` before the command, or set `GITURA_SERVER=<url>` once for every script on the host; `--server` wins over `GITURA_SERVER`, which wins over the followed server, and `--local` keeps the desktop database even when either is set. In server mode the CLI uses the remote bridge's sign-in on that host, and a post's `reply_command` runs on that host, as for an agent's post through the bridge.

An item has a title, a markdown body, links, up to eight action buttons and a reply box. A stable `key` makes the next run update its item instead of adding one. An item can also say where it came from: `repo` (`owner/repo`) names the GitHub repository it is about, and `session` (`app`, `id` and an optional `url`) the agent session that asks, which the item links to with **Open session**. When you answer, gitura runs the item's `reply_command` (an argv, no shell) with your answer on stdin and shows its output in the run panel, so the answer can reach a T3 Code thread, a resumed Claude Code or Codex session, a webhook or a script; an agent still running can wait for it with `wait_for_inbox_events` instead. The agent answers you in the same item with `reply_to_inbox_item`, so the item reads as a conversation under the original post, and it opens again for your next response. Items go from open to actioned once your answer reaches the agent, and to done when it closes them or you dismiss them.

## Server build

`just build-server` builds `bin/gitura-server`, which needs no GTK or WebKit. `gitura-server serve` serves gitura to browser tabs for many GitHub users, each signed in with their own account (see [Authentication](#authentication)). Signed-out visitors see the [website](https://gitura-app.github.io)'s landing page, with Sign In With GitHub in place of the downloads; it comes from the `landing` submodule, which `just build-server` checks out. Set at least these in its environment or in a `.env` beside it:

| Variable | Value |
| --- | --- |
| `APP_KEY` | `base64:` and 32 random bytes in base64 (`head -c 32 /dev/urandom \| base64`); it encrypts sessions and stored GitHub tokens |
| `APP_URL` | The public URL, such as `https://gitura.example.com`; the server answers only that host |
| `DATABASE_URL` | `sqlite:gitura.sqlite` (relative to `APP_BASE_PATH`) or a `postgres://` or `mysql://` URL; add `?tls=true` to a `mysql://` URL that crosses a network, so the connection is encrypted and the server's certificate checked |
| `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` | The GitHub OAuth App users sign in with |
| `SERVER_HOST`, `SERVER_PORT` | Where it listens; `127.0.0.1:8000` by default |
| `TRUSTED_PROXIES` | The addresses of the reverse proxy in front of it, as IPs or networks separated by commas. Without it every visitor seems to come from the proxy over plain HTTP, so they share one sign-in rate limit. Not needed on Laravel Cloud |

Each release has the server for Linux as `gitura-server-linux-amd64`. Run `gitura-server migrate --force` before the first start and after each upgrade, and `gitura-server schedule:run` every minute from cron or a timer. Keep it to one process: each user's live updates and rate limits live in its memory.

The server never reads its own disk or runs commands for a user, so its tabs have no local reviews, commands, run panel or project folders. Tours open from a file upload and save as a download, and links open in a new tab. [`press/demo-server.sh`](press/demo-server.sh) runs it locally for recording demos.

### Laravel Cloud

The server also runs on Laravel Cloud, as a Go application with a Serverless Postgres database attached:

| Setting | Value |
| --- | --- |
| Build command | `cd frontend && npx --yes bun@1.4.4 install --frozen-lockfile && npx --yes bun@1.4.4 run build && cd ..`, then `CGO_ENABLED=0 go build -tags purego -o app .` |
| Start command | `./app serve` (with no arguments the binary opens the desktop window) |
| Deploy command | `./app migrate --force` |
| Request timeout | 60 seconds, Cloud's maximum, so `GITURA_MCP_MAX_WAIT_SECONDS` stays at its default of 50 |
| Replicas | 1: each user's live updates and rate limits live in that one process |
| Scheduled command | `./app users:prune-idle` daily, since Cloud's scheduler isn't available for Go applications |
| `APP_KEY` | Set it yourself: Cloud doesn't generate one for Go applications |
| `PGSSLMODE` | `require`: Cloud's Postgres refuses unencrypted connections, and its certificate doesn't match the `*.pg.laravel.cloud` hostname, so `verify-full` fails |

## Install

### Download a release

Prebuilt binaries for Linux, macOS, and Windows are attached to every
[release](https://github.com/gitura-app/gitura/releases/latest), with SHA-256 checksums.

### Nix

```sh
nix run github:gitura-app/gitura
```

### Build from source

See [Development](#development).

## Requirements

### Runtime

| Platform | Dependencies                        |
| -------- | ----------------------------------- |
| macOS    | None beyond the app bundle          |
| Linux    | `libgtk-4-1`, `libwebkitgtk-6.0-4`, and a running Secret Service provider such as GNOME Keyring or KeePassXC, which keeps the key to the app's database |
| Windows  | None beyond the app bundle          |

The [server build](#server-build) needs no GTK or WebKit.

### Environment

Builds sign in through gitura's own OAuth App. To use your own instead, set

```sh
GITHUB_CLIENT_ID=<your GitHub OAuth App client ID>
```

in `.env` (`just init` creates it from `.env.example`). `just dev` and `just build` inject it into the binary via `-ldflags`.

### GitHub OAuth App

Create an OAuth App at **GitHub → Settings → Developer settings → OAuth Apps** with:

- **Authorization callback URL**: `http://localhost` (Device Flow does not use a callback, but GitHub requires a value)
- Copy the **Client ID** into `GITHUB_CLIENT_ID`

No client secret is needed — the app uses the
[Device Authorization Grant](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow).

The requested scope is **`repo`**, required for the GraphQL mutations that resolve and
unresolve review threads on private repositories.

## Authentication

Sign-in uses GitHub Device Flow:

1. Click **Sign in with GitHub** — a user code is displayed in the app
2. Visit the verification URL (opened automatically in your browser)
3. Enter the code and authorize the app
4. The app polls GitHub and, on success, stores the token encrypted in its database

The key that decrypts it (`APP_KEY`) lives in the OS native keychain, never beside the database. A token an older version kept in the keychain moves into the database on first start.

The Laravel server build (`gitura serve`) signs each user in through a GitHub OAuth App's web flow instead, with the same `repo` scope: set `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` to the app's credentials, with `/auth/github/callback` as its callback URL. It can be the desktop's own OAuth App, whose device flow doesn't use the callback URL. Use an OAuth App, not a GitHub App: a GitHub App's tokens can write only to repos it is installed on, so marking files viewed, commenting and reviewing fail on everyone else's. Each user's preferences live in the database; the desktop keeps them in `settings.toml`.

Open sign-up has limits, each set by an environment variable (0 turns a limit off). The desktop has none of them.

| Variable | Default | Limit |
| --- | --- | --- |
| `GITURA_RATE_PER_MINUTE` | 300 | Requests a minute per user to the app's JSON routes |
| `GITURA_STRICT_RATE_PER_MINUTE` | 60 | Requests a minute per user that write or load pull requests from GitHub, counted on top |
| `GITURA_SIGNIN_RATE_PER_MINUTE` | 10 | GitHub and MCP sign-in requests a minute per IPv4 address or IPv6 /64 network |
| `GITURA_MAX_OPEN_INBOX_ITEMS` | 200 | Inbox items per user that aren't done |
| `GITURA_MAX_OPEN_GUIDES` | 50 | Guided reviews per user that aren't finished |
| `GITURA_MAX_OPEN_GRILLS` | 20 | Grills per user that aren't finished |
| `GITURA_MAX_INBOX_BODY_BYTES` | 65536 | Size of an inbox item's body |
| `GITURA_MAX_TOUR_BYTES` | 262144 | Size of a guided review's tour, or of the stops an agent adds at once |
| `GITURA_MAX_VISUAL_BYTES` | 1048576 | Size of a grill's visual HTML |
| `GITURA_MAX_USERS` | 0 | Users who can sign in; new GitHub users past it join a waitlist |
| `GITURA_IDLE_DAYS` | 180 | Days unused before an account and all its data are deleted |
| `GITURA_MAX_OPEN_REPLY_PROPOSALS` | 500 | Proposed replies per user not yet posted or discarded |
| `GITURA_MAX_REPLY_PROPOSAL_BYTES` | 65536 | Size of a proposed reply, and of the text you post in its place |
| `GITURA_PR_POLL_SECONDS` | 60 | Seconds between checks for changes to the pull requests a user has on screen; 0 turns live updates off |
| `GITURA_MCP_MAX_WAIT_SECONDS` | 50 | Longest an agent's `wait_for_*` call on `/mcp` blocks; keep it under your proxy's request timeout |

Web push sends a tab's notifications to the browser while gitura isn't open. It is off until both keys are set; `gitura vapid:keys` prints a fresh pair as env lines:

| Variable | Default | Use |
| --- | --- | --- |
| `GITURA_VAPID_PUBLIC_KEY` | none | Public key browsers subscribe with |
| `GITURA_VAPID_PRIVATE_KEY` | none | Private key that signs each push; keep it secret |
| `GITURA_VAPID_SUBJECT` | `APP_URL` | A `mailto:` or `https:` contact push services may use to reach you; web push stays off without one |

Rate limits count in the cache store (`CACHE_STORE`, memory by default, so one process). `gitura users:admit N` lets in the N users who have waited longest. `gitura users:prune-idle` deletes idle accounts; the scheduler runs it daily, so run `gitura schedule:run` from cron every minute. Users delete their own account in **Settings → Account**, which also revokes the app's GitHub grant.

Agents reach the server build's tools at `<APP_URL>/mcp`. They sign in with MCP sign-in: gitura is the OAuth 2.1 authorization server (dynamic client registration, PKCE, refreshing tokens), so an MCP client that supports OAuth opens the browser, you allow it on a consent page, and it gets a token for your account only. Settings → **Agents** lists the agents you signed in and signs them out. Any other agent connects through the remote bridge, which signs in the same way once, keeps its token in the system keyring, and sends the files that `html_path` and `tour_path` name, since the server never reads its own disk or runs commands for you. For the same reason the server refuses `reply_command` on a direct connection, while the bridge keeps it on the agent's machine: the server only learns that the item has a command there, queues your response for that bridge's sign-in (even while it is offline), and the bridge runs the command when it collects the response and reports the exit code and output, which show in the item's history. The item shows whether your response waits for the bridge or runs on its machine, with **Stop** to take it off the queue or stop the run; the bridge stops a run after 1 hour. A bridge told to exit (SIGTERM, Ctrl-C or the agent session ending) waits for its running reply commands; a second SIGTERM or Ctrl-C stops them. The bridge keeps its state in `$XDG_STATE_HOME/gitura` (by default `~/.local/state/gitura`):

```sh
claude mcp add gitura -- gitura mcp --server https://gitura.example.com
```

On a host with no Secret Service or browser, such as a container you reach over SSH or WSL, sign in once from a terminal there. The bridge keeps the sign-in in `${XDG_STATE_HOME:-~/.local/state}/gitura/` (the directory 0700, each server's file 0600) whenever no session bus or no `org.freedesktop.secrets` is reachable, and `--sign-in-file` forces that; a keyring that is there but locked stays an error. `gitura mcp login` signs in and exits:

```sh
gitura mcp login --server https://gitura.example.com --code
```

Open the link it prints in a browser on any computer, allow the bridge, and paste the code the page shows into the terminal. Over SSH it does this without `--code`. The server must be new enough to show a code; with an older one, forward a port instead: `ssh -L 8765:127.0.0.1:8765 host`, then `--callback-port 8765` in place of `--code`. Scripts on the host can then post with `gitura inbox --server https://gitura.example.com post` (or with `GITURA_SERVER` set): the CLI uses the bridge's sign-in and never opens a browser, and keeps a post's `reply_command` in the bridge's state, so the bridge running on that host runs it when you respond. The agent's `gitura mcp --server …` then finds the sign-in on its own, whatever its environment: once a server's sign-in file exists, every bridge uses it, so `--sign-in-file` is needed only at sign-in.

On NixOS, such a host needs only the flake's `bridge` package: a `gitura` that runs `gitura mcp [login] --server …` and `gitura inbox --server …` and nothing else, with no GTK, WebKit or frontend in its closure.

```sh
nix profile install github:gitura-app/gitura#bridge
```

### Desktop app on a server

If you move between computers, have the desktop app follow your gitura server: open Settings → **Server**, enter the server's URL and connect (or run `gitura connect <url>`; a running app picks it up when it restarts). Over SSH, or with `gitura connect --code <url>`, you open the link on any computer and paste the code it shows into the terminal. Otherwise gitura opens the server's sign-in page in your browser, where you allow "gitura app on <host>". From then on the app shows the server's inbox, guided reviews and grills instead of this computer's, updates live as they change, and answers through the server, so every computer you connect sees the same items. The address is kept as `server` in `settings.toml`, and on that computer `gitura mcp` and `gitura inbox` relay to it without `--server`, already signed in: the app trades its own token for the bridge's (an OAuth token exchange), so you allow it once per computer. A `gitura mcp` that was already signed in to the server keeps its own sign-in; disconnect and connect again to sign it in as the app's account. Restart agents' MCP connections after you connect or disconnect, since a running `gitura mcp` keeps the destination it started with. When an agent there starts a review or grill while the app is closed, the bridge starts the app to show it.

The app's sign-in can only read and answer what agents post, through the server's `/api` routes, and an agent's token can't reach them, so an agent can't answer its own questions. A local review stop opens a checkout on the computer you're on: the path the tour names when it holds that repository, else a clone gitura knows, else the folder you pick. A reply command still runs on the computer whose bridge posted the item, once that bridge collects your response. Disconnect in the same place (or run `gitura disconnect`) to go back to this computer's own items, which stay where they were. That signs out both the app and `gitura mcp` on this computer; you can also sign either out under the server's Settings → **Agents**.


### Embedding gitura in another program

A program on your computer, such as an editor, can show gitura in a web view or an iframe. It runs `gitura embed --ancestors http://127.0.0.1:8799` (the origins of the pages that frame it, comma-separated) and opens the address printed on stdout, adding `&pr=owner/repo%23123` for a pull request or `&notice=inbox` for the inbox. The page uses the desktop app's GitHub sign-in and settings, without what needs a desktop window: local reviews, commands and project folders.

One `gitura embed` serves several pages, each on its own pull request; keep it to five in one browser, which opens at most six connections to an address and needs one for each page's live updates. It exits 30 seconds after its last page closes (`--idle 8h` changes that) unless you have review comments you haven't submitted. Those live in that process, so reopen the same address to get them back; they are gone once its stdin ends, as it does when the program quits. The address holds a key that lets a browser act as you in gitura, so don't log or share it. The page keeps the key in its path rather than in a cookie, which the browser would send to every other port of your computer.

The program can also call gitura's JSON routes itself and draw its own interface, sending the address's key as `Authorization: Bearer <key>`. It follows the desktop app when you sign out or in there; a 401 means nobody is signed in:

| Route | Does |
| --- | --- |
| `POST /ui/prs/status` | Status, checks and unresolved count of up to 100 `prs` (`{owner, repo, number}`) and 100 `heads` (`{owner, repo, branch}`); with `"watch": true`, reports their changes for 10 minutes |
| `GET /ui/events` | Server-sent events: `pr:updated`, `proposal:updated`, `inbox:updated` and others. An open stream also keeps `gitura embed` running |
| `/ui/prs/{owner}/{repo}/{number}/…` | One pull request: `overview`, `threads`, `threads/{id}/replies`, `threads/{id}/resolve`, `files`, `review/…`, `stack`, `merge` |
| `GET /ui/proposals`, `POST /ui/proposals/{id}/post`, `DELETE /ui/proposals/{id}` | Replies agents proposed |
| `GET /ui/inbox/items`, `POST /ui/inbox/items/{id}/respond` | The inbox; an item's `repo` and `session` say where it came from |

These are the routes gitura's own frontend uses (`routes/`, types in `frontend/src/types/model.ts`), and they can change between releases.

## Development

### Prerequisites

- Go 1.27+
- [Bun](https://bun.sh) (the frontend workspace is Bun-managed)
- [just](https://just.systems), which runs the recipes below
- The [Wails v3](https://v3.wails.io) CLI, pinned as a Go tool in `go.mod`: the `just` recipes and Taskfiles call `wails3`, so outside the Nix shell run `go install tool` once to put that version on your `PATH`
- [golangci-lint](https://golangci-lint.run), for `just check`
- On Linux: `libgtk-4-dev`, `libwebkitgtk-6.0-dev`

A Nix flake is provided — `nix develop` (or `direnv allow`) gives you all of the above, plus a `wails3` wrapper for the pinned CLI.

### Common tasks

```sh
just init          # create .env from .env.example, once after cloning
just dev           # hot-reload dev server (injects GITHUB_CLIENT_ID from .env; Vite on $WAILS_VITE_PORT, default 9245)
just build         # build for the current platform → bin/
just build-server  # multi-user server build (-tags purego) → bin/gitura-server
just bindings      # regenerate frontend/src/bindings/ after changing a bound method or its types
just check         # the checks CI runs: Go tests, lint and vets, then the frontend's lint, dead-code check, type-check, tests and build
```

`bun install` in `frontend/` also installs a git pre-commit hook that lints the staged frontend files and checks staged Go files with `gofmt -l`; `VP_GIT_HOOKS=0 git commit` skips it.

`just --list` shows the rest. Builds run through the Taskfiles (`Taskfile.yml`, `build/`), which skip steps whose inputs haven't changed.

> **Note**: build each platform natively; the app needs cgo (SQLite, and GTK/WebKit on Linux).

## Project structure

```text
.
├── main.go                 # Entry point: Laravel commands (serve, migrate, users:*), `gitura mcp|inbox|connect|disconnect`, else the desktop window
├── bridge.go               # Entry point of the headless bridge build (-tags bridge): only `gitura mcp|inbox --server`
├── mcp.go, inbox.go        # `gitura mcp` and `gitura inbox`, shared by every build
├── embed.go                # `gitura embed`: the desktop's UI on a loopback port, for a page in another program
├── assets.go, assets_dev.go # Embedded frontend/dist (production) or none (dev, build tag)
├── landing_server.go, landing_other.go # The landing page guests see on the server build, embedded from landing/; empty elsewhere
├── Taskfile.yml            # Wails build/package tasks (includes build/**/Taskfile.yml)
├── justfile                # Developer recipes (`just --list`)
├── bootstrap/              # The Laravel application: the server build's options, and the desktop's database, APP_KEY and local-user guard
├── routes/                 # JSON routes under /ui, /api and /mcp, one file per feature
├── handlers/               # Route handlers, one package per feature
├── models/                 # Laravel models: users, inbox, guides, grills, reply proposals, PRs, OAuth sign-ins, push subscriptions
├── database/migrations/    # Forward-only migrations, portable across SQLite, Postgres and MySQL
├── services/               # What handlers share across requests: each user's App, the live event hub, sign-up guards, web push keys
├── commands/               # Console commands (users:admit, users:prune-idle, vapid:keys) and their schedule
├── tests/                  # Feature tests of the server build
├── internal/
│   ├── embed/              # The key, host and origin checks in front of `gitura embed`, and its idle exit
│   ├── agentsock/          # The app's MCP socket and the `gitura mcp` stdio bridge that reaches it
│   ├── agentstore/         # What the guide, grill, inbox and reply proposal stores share: quotas, timestamps, waiters, the cross-process poller
│   ├── app/                # App, one file per domain (pr_* for the PR list and local checkouts, desktop_* for desktop-only calls, …), and Desktop, the Wails service binding them
│   ├── auth/               # GitHub OAuth 2.0 Device Flow
│   ├── conventions/        # Repo-wide convention checks run by go test (test names)
│   ├── filelock/           # Cross-process file locks: settings.toml, the bridge's sign-in and reply poll
│   ├── fonts/              # System font listing
│   ├── fsutil/             # Small file helpers: directory checks and atomic private writes
│   ├── ghapi/              # GitHub REST + GraphQL API client
│   ├── gitlocal/           # Local git working-tree diffs
│   ├── grill/              # Grills: question validation, store and MCP tools
│   ├── guide/              # Guided reviews: tour.json format, store and the MCP server
│   ├── inbox/              # Inbox: item validation, store, MCP tools and the `gitura inbox` command
│   ├── keyring/            # OS keychain: the desktop's APP_KEY and the remote bridge's sign-ins (go-keyring, or a file on headless hosts)
│   ├── live/               # Server build: each user's live event streams
│   ├── logger/             # Structured slog logger (GITURA_LOG_LEVEL)
│   ├── model/              # Shared DTO types (Go ↔ Vue boundary)
│   ├── proposal/           # Reply proposals: replies to review threads an agent drafts and the user posts, their store and post claims
│   ├── prtools/            # The MCP tools that let agents read pull requests and propose replies
│   ├── prwatch/            # Polls the pull requests on screen and reports what changed
│   ├── push/               # Server build: web push to subscribed browsers (VAPID)
│   ├── remote/             # Talking to a gitura server: the `gitura mcp --server` bridge, `gitura inbox --server`, the followed server's sign-in
│   ├── review/             # The PR review engine: a Session per PR and one for the local checkout, with files, threads and viewed marks, the pending review and its submodule routing
│   ├── runner/             # CLI command execution for review comments
│   ├── settings/           # User preferences (settings.toml)
│   ├── testdb/             # Migrated databases for package tests (SQLite, or MySQL with TEST_DATABASE_URL)
│   ├── testgithub/         # Fake api.github.com for tests
│   └── unidiff/            # Unified-diff hunk parser
├── skills/                 # Agent skills published for other projects (gitura-guided-review, gitura-grill, gitura-inbox, gitura-review-replies)
├── landing/                # Submodule of the website (gitura-app.github.io), whose landing page the server build shows guests
├── press/                  # Media kit: brand assets, screenshots, demo-video sources and the sample-repo seed
├── docs/                   # architecture.md: how the builds, the bridge and a followed server fit together
├── frontend/src/
│   ├── api/                # Typed clients for the JSON routes
│   ├── components/         # comment/, diff/, grill/, guide/, inbox/, layout/, markdown/, motion/, pr/, run/, settings/, shell/, ui/ (shadcn-vue)
│   ├── composables/        # useAuth, useCommentThreads, useDiffReview, usePRFilters, …
│   ├── lib/                # Framework-free helpers: agents/, diff/, markdown/, platform/, pr/, and shared ones (time, utils, …)
│   ├── pages/              # AuthPage, PRListPage, PRReviewPage, LocalReviewPage, GuideListPage, GuidePage, GrillListPage, GrillPage, InboxPage, SettingsPage
│   ├── types/              # Shared frontend types
│   └── bindings/           # Generated Wails bindings (`just bindings`; do not edit)
└── build/                  # config.yml, platform Taskfiles, icons and packaging assets used by `wails3`
```

## Credits

Grills are based on [grill-with-ui](https://github.com/jasonku09/grill-with-ui) by Jason Ku, MIT licensed: its interview method, question levels, ratings, option comparison, visuals and design doc. The adapted skill and its license notice are in [`skills/gitura-grill`](skills/gitura-grill/).

## License

Copyright (C) 2026 Victor R. Licensed under [AGPL-3.0](LICENSE).
