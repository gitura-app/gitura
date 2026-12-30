---
name: gitura-inbox
description: Post a decision for the user to the gitura desktop app's inbox, with buttons and a reply box, and get their answer back later through a command gitura runs or by waiting on events. Use in a scheduled or unattended run, or whenever an agent needs a human decision it can't get in the session.
---

# Inbox in gitura

An **inbox item** is one decision you need from the user: a title, the full context, and **actions** (buttons) that answer it. It waits in gitura's Inbox until the user responds or dismisses it. Their **response** (an action, free text, or both) comes back to you as plain text.

The inbox is for when nobody is there to ask. If the user is in this session, ask them here.

## Steps

### 1. Connect

Look for gitura's MCP tools: `post_inbox_item`, `reply_to_inbox_item`, `close_inbox_item`, `list_inbox_items`, `wait_for_inbox_events`. If they are missing, use the CLI (below) or ask the user to add the MCP server:

```sh
claude mcp add gitura -- gitura mcp
```

```json
{ "mcpServers": { "gitura": { "command": "gitura", "args": ["mcp"] } } }
```

Posting never opens or raises a window. With gitura running, the item appears within a second; with it closed, the item is stored and appears the next time gitura opens. `gitura mcp` with no gitura running serves the tools itself and starts nothing.

When the user's desktop app follows a gitura server (Settings → Server, saved as `server` in its `settings.toml`), plain `gitura mcp` relays to that server on its own, already signed in through the app, and the app shows what you start there; no `--server` or sign-in needed. A `gitura mcp` started before the app connected or disconnected keeps its old destination: if what you start doesn't show in the app, ask the user to restart the MCP connection (`/mcp` in Claude Code). A `gitura mcp` already signed in to that server keeps its sign-in, which may be another account's; disconnecting and connecting again in the app's Settings → Server signs it in as the app's account.

**On a gitura server** (the user's gitura runs in a browser at a URL): connect the agent to `<URL>/mcp` directly, if its client supports MCP sign-in (OAuth), or through the remote bridge:

```sh
claude mcp add gitura -- gitura mcp --server https://gitura.example.com
```

The bridge opens the browser to sign in once and keeps the token in the system keyring. On a host with no keyring or browser (over SSH, WSL), sign in once from a terminal there with `gitura mcp login --server <url> --code`, which prints a link to open on any computer and takes the code that page shows; the sign-in then lives in `~/.local/state/gitura/` (see the README). A server never reads files or runs commands for you, so `reply_command` works only through the bridge: the bridge keeps the command on your machine (the server never sees the argv), and when the user responds in the browser, the server queues the response for that bridge, which runs the command there and sends back its exit code and output. Another bridge on the same machine and user may run it, never one on another machine. The response waits on the server while no bridge is running and runs once one starts. Connected straight to `<URL>/mcp`, the server refuses `reply_command`: get the answer with `wait_for_inbox_events`, or `list_inbox_items` on your next run.

The **CLI** posts, replies, closes and lists without MCP, from any script. It has no `wait_for_inbox_events`: get the answer through `reply_command`, or `gitura inbox list` on a later run.

| Command | Does |
| --- | --- |
| `gitura inbox post < item.json` | Posts the item on stdin; prints its id. |
| `gitura inbox reply <id\|key> < message.json` | Answers the user's response in the item ([step 4](#4-act-reply-and-close)); prints its id. |
| `gitura inbox close <id\|key> [--note text]` | Marks the item done. |
| `gitura inbox list [--json] [--status open\|actioned\|done] [--source name] [--repo owner/repo]` | Lists items, newest first. |

A `validation:` error names the field to fix; exit code 2 is bad usage.

By default the CLI works on the **desktop app's** database on this machine, or on the server the app follows (`server` in `settings.toml`). When the user's agents use another gitura server (their MCP config runs `gitura mcp --server <url>`), post there instead, or the user never sees the item:

- `gitura inbox --server <url> post < item.json` (the flag goes before the command), or `GITURA_SERVER=<url>` in the environment. `--server` wins over `GITURA_SERVER`, which wins over the followed server; `--local` forces the desktop database.
- It signs in as the bridge on this host does. If it says `not signed in`, ask the user to run `gitura mcp login --server <url>` there; the CLI never opens a browser.
- A `reply_command` stays on this machine, and the `gitura mcp --server <url>` bridge running here runs it when the user responds, exactly as for a post through MCP. While no bridge runs, the server keeps the response until one starts.
- The headless `bridge` build runs only this server mode.

### 2. Write the item

The body is all the user sees, so make it **self-contained**: everything needed to decide without opening anything else, drafts in full.

```json
{
  "key": "support:48213",
  "source": "Support ticket sweep",
  "title": "Reply to #48213: charged twice for the annual plan",
  "summary": "Draft: apologise, refund the second charge, 5 to 10 business days",
  "body_md": "**Customer:** Dana Ruiz, annual plan since 2024\n\n> I was charged twice on March 3 ...\n\nStripe shows two charges 40 seconds apart; the second is refundable.\n\n### Draft reply\n\nHi Dana, sorry about that. ...",
  "links": [{ "label": "Ticket #48213", "url": "https://support.example.com/t/48213" }],
  "repo": "acme/billing",
  "session": { "app": "codex", "id": "<session-id>" },
  "actions": [
    { "id": "send", "label": "Send", "style": "primary", "message": "Send the draft as written and refund the second charge." },
    { "id": "shorter", "label": "Make it shorter", "message": "Rewrite the draft in three sentences or fewer and post it again." },
    { "id": "skip", "label": "Don't reply", "style": "danger", "message": "Close the ticket without replying." }
  ],
  "reply_command": { "argv": ["codex", "exec", "resume", "<session-id>", "-"], "cwd": "/home/me/support-bot" }
}
```

| Field | What to put there |
| --- | --- |
| `source` | Required. Who asks, the same on every run (`Support ticket sweep`); the inbox groups by it. |
| `title` | Required. The decision needed, one line. |
| `key` | A name stable across runs (`support:48213`). See [Re-runs](#re-runs). |
| `summary` | The one line under the title in the list: what the draft says, what is at stake. Default: the start of `body_md`. |
| `body_md` | Markdown: the context and any draft, readable end to end. |
| `links` | Up to 20 `{ "label", "url" }`, `http` or `https` only. |
| `repo` | The GitHub repository the decision is about, as `owner/repo`. Programs use it to start a session in the right project, and `list_inbox_items` and `gitura inbox list --repo` filter by it, in any case. |
| `session` | Your own session, `{ "app", "id", "url" }`, so the user can get back to it. `app` (`t3`, `pi`, `claude`: 1 to 64 letters, digits, `.`, `_`, `-`) and `id` (one line, up to 300 bytes) are required; with `url` (`http` or `https`) the item shows an **Open session** link. |
| `actions` | Up to 8 buttons, in order: `id` (1 to 64 letters, digits, `.`, `_`, `-`, unique in the item), `label`, `message` (what clicking it tells you, so the answer reads on its own), `style` (`default`, `primary` or `danger`). |
| `allow_reply` | Shows a free-text reply box; default `true`. The user can reply alone or with an action. |
| `reply_command` | The command gitura runs with the response. See [step 3](#3-get-the-answer). |
| `done_on_response` | `true` when the response settles the item, so you won't close it yourself. A done item takes no replies from you. |

Lines (`key`, `source`, `title`, `summary`, labels) take up to 300 bytes; `body_md` up to 256 KB.

#### Re-runs

A scheduled run posts the same decisions again. Posting a `key` whose item is not done **updates** that item in place: new content, back to `open`, moved to the top. Fields you leave out are cleared, `repo` and `session` too, so send them every time. A key whose item is done gets a new item. So give every item a key derived from what it is about (the ticket, the PR, the date), and post on every run without checking first. To answer what the user wrote, [reply](#4-act-reply-and-close) instead: a re-post replaces the text they responded to.

### 3. Get the answer

Pick one way per item.

**`reply_command`**: gitura runs it when the user responds, with the response on stdin. Use it when the posting run ends before the user answers, which is the usual unattended case: the command wakes whatever should act.

- `argv` runs as is, **no shell**: no `~`, `$VAR`, globs, pipes or quoting. Each argument is one array entry. Name the program by absolute path when it may not be on the app's `PATH`.
- `cwd` is absolute; default gitura's own working directory.
- The output streams to gitura's run panel (through a server's bridge: the end of it shows in the item's history, the user can stop the run from the item, and the bridge stops it after 1 hour). Exit 0 moves the item to `actioned` (or `done` with `done_on_response`), unless you replied in the item meanwhile, which keeps it open for the user. Any other exit keeps it open with the error in its history, and the user can respond again.

| Reaches | `argv` |
| --- | --- |
| A T3 Code thread | `["t3", "thread", "send", "<threadId>", "-"]` |
| A Claude Code session | `["claude", "--resume", "<session-id>", "-p"]`, with `cwd` set to the session's project directory |
| A Codex session | `["codex", "exec", "resume", "<session-id>", "-"]` |
| A webhook | `["curl", "--fail", "--data-binary", "@-", "http://localhost:8787/hook"]` |
| Your own script | `["/home/me/bin/handle-answer", "--ticket", "48213"]`, reading stdin |

Put the id of the session to resume in `argv` at posting time: read it from your harness (for example the session id it prints or passes in its environment).

**`wait_for_inbox_events`**: for an agent still running when the user answers. Loop on it with `after_seq` set to the `last_seq` from `post_inbox_item`, then from each call; pass `item_id` to watch only your item. Keep `timeout_seconds` (1 to 300, default 50) under your tool-call time limit; no events only means the timeout passed, so call it again. A `response` event moves the item to `actioned` (or `done`) as it is logged.

Either way the response is this text, on stdin or in a `response` event's `message`:

```text
The user responded to a gitura inbox item.

Item: 6f1c2a9e-0b7d-4c3e-9a51-2d8e4f7b1c30
Key: support:48213
Source: Support ticket sweep
Title: Reply to #48213: charged twice for the annual plan

Action: Make it shorter (shorter)
Rewrite the draft in three sentences or fewer and post it again.

Reply from the user:
Keep the refund timeline in.
```

`Key` appears only when the item has one; the `Action` block only when the user clicked one (its second line only when it has a `message`); the reply only when they wrote one. The event also carries `action_id`, `action_label` and `text` separately.

Other events: `command` (a reply command ended: `exit_code`, `error`), `dismissed` (the user dropped the item; it is done, do nothing), `closed`, `posted`, `reposted`. Your own replies are not returned.

### 4. Act, reply and close

Act on the response. When it asks for a change or a question back (`Make it shorter`), **reply** in the item: the user sees their response and your answer under the original post, as a conversation, and the item is `open` again.

- MCP: `reply_to_inbox_item` with `id` or `key` (not both) and the fields below.
- CLI: `gitura inbox reply support:48213 < message.json`, with the fields as JSON.

| Field | What to put there |
| --- | --- |
| `body_md` | Required. Markdown: your answer, or the revised draft in full. |
| `summary` | The line under the title in the list. Default: the first line of `body_md`. |
| `actions` | Buttons that replace the item's. Leave it out to keep them; `[]` removes them. |

Each reply notifies the user. After 10 in a row without a response, gitura refuses more until they respond.

The next response reaches you the same way as the first: through the item's `reply_command`, or by waiting on. When waiting, go on from the `last_seq` you already have, so a response sent while you worked isn't missed. A `gitura` or server without `reply_to_inbox_item` is older: post the revised item again under the same key there.

When you are done, close it with what you did, which shows in the item's history:

- MCP: `close_inbox_item` with `id` or `key` (not both) and `note`.
- CLI: `gitura inbox close support:48213 --note 'Sent the reply and refunded the second charge'`.

A key closes its item that is not done. Skip this when you posted with `done_on_response: true`, the right choice when the reply command is the whole follow-up (a fire-and-forget webhook, a message into a thread that won't call back).

**Statuses:** `open` (waiting on the user) → `actioned` (the response reached you) → `done` (closed by you, by `done_on_response`, or dismissed by the user). `list_inbox_items` or `gitura inbox list` show where each item stands, so a run can pick up what an earlier one left.
