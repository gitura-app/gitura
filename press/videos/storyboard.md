# gitura promo videos: storyboard

**Code review for the agent era.** Every beat shows something GitHub's web review can't do. Checked against the running app (`just demo-server`, `gitura-dev`, dark theme, 1280×800) on the seed run below. PR numbers are that run's; each re-seed opens new ones, so scenes look PRs up by title. Icons are names in `overlay.js`'s `I` map. Captions are **bold line** / sub line.

## 1. Demo (about 90 s, voiced, music)

Step chips: 1 Guided review · 2 Hand off a comment · 3 Stacks · 4 Files · 5 Outdated threads · 6 Submodules · 7 Local changes · 8 Ignored commenters.

| # | page/view | action (exact clicks and keys) | caption | icon | spoken line (`d.say` key) | PR | s |
|---|---|---|---|---|---|---|---|
| 0 | Intro card | `d.intro('Code review for <em>the agent era</em>', 'A desktop app for GitHub reviews', [['bot','Guided reviews'],['terminal','Run commands'],['list-tree','Stacks'],['folder-git-2','Local changes']])` | (card) | — | `intro`: This is Gih-too-rah. Code review for the agent era, right on your desktop. | — | 5 |
| 1a | Guided reviews → "Offline trips stack" | Off camera: the tour agent has called `start_review`. Rail **Guided reviews**, click "Offline trips stack", **Start with stop 1**, `Alt+]` → "2 of 3 · Cache trips for offline use". Ring **What to check**, then **Where to look**. | **Let an agent lead the review** / A verdict at each stop; ask why, get an answer | bot | `guide`: Start with a guided review. An agent plans the three P R stack in merge order, with notes and what to check at every stop. | #65–#67 | 9 |
| 1b | Same stop | Click the **Request changes** verdict (`[aria-label="Verdict"] [aria-label="Request changes"]`). Type `Why would a corrupt entry break the list?` into **Message to the agent**, `Ctrl+Enter`. Cut the agent's thinking (~40 s). Ring the **Agent** reply under **Conversation**. | (held) | — | `ask`: Record a verdict, ask why, [pause] and the answer lands right next to the diff. | #66 | 8 |
| 2a | #64 Conversation | `q` back, open "Rate-limit the trips API", rail **Conversation** (opens on **Unresolved 1**: the load balancer thread). Click **Run comment** (the one command, "Ask Claude Code", runs; **Run History** opens with a spinner). Footer reads **Run in** `/tmp/trailhead-rate-limit`. | **Hand a comment to your coding agent** / **Run comment** runs Claude Code in the PR's checkout | terminal | `run`: Rather not fix a comment by hand? **Run comment** hands it to your coding agent, in a local checkout of the P R. | #64 | 7 |
| 2b | Run History | Cut the run's wait (18–20 s, `claude -p` prints only at the end). Click the **Ask Claude Code · exit 0** row to expand; ring **Output** (`VALID`, two sentences, a 3-line diff). | (held) | — | `runOut`: Its verdict and a proposed fix land in the run panel. | #64 | 6 |
| 3 | Pull requests, **List** | Rail **Pull requests**. Click **Tree**. Ring "Cache trips for offline use, stacked on #65", then "Refresh cached trips on reconnect, stacked on #66". | **Stacks, as a tree** / **Tree** nests each PR under the one it builds on | list-tree | `tree`: GitHub lists a stack flat. Switch to **Tree**, and each P R nests under the one it builds on. | #65–#67 | 7 |
| 4a | #68 Files, **File 1 of 6** (`tests/Badge.test.ts`) | Click **List** back, open "Redesign the trip card", rail **Files changed** (cut the load). Click **Filter files** (`[aria-label="Filter files"]`), **Hide test files** (2), `Escape`: the chip reads **2 hidden** and `tests/` leaves the file list. | **Hide the noise** / **Filter files** · Hide test files | file-diff | `files`: In **Files**, hide the test files, then review from the keyboard. | #68 | 4 |
| 4b | #68 Files | `n` → Badge.vue (**File 3 of 6**, Added). `n` → TripCard.vue (**Modified**, side by side), `n` `n` down to the style block (`1rem`→`1.25rem`, `border`→`border-radius` marked, connectors between the panes). `v` → TripCard.vue viewed, **File 5 of 6** legacy.css. | **Review from the keyboard** / <code>n</code> next change · <code>v</code> mark viewed | keyboard | `keys`: N walks every change, and on into the next file. Connectors map each block, and changed words light up. V marks it viewed, and moves on. | #68 | 10 |
| 5 | #69 Conversation | Open "Show distances in miles or kilometres" (cut the load), rail **Conversation** (**Unresolved 3**). `→` `→` to **Thread 3 of 3** (viicslen, `src/lib/geo.ts:26`, **Outdated**). Click **Show current code**: "The commented line is no longer in the file; showing the code around where it was." and the new `toFixed(digits)`. Ring that block. | **Outdated? See the code now** / **Show current code** on any outdated thread | rotate-ccw-clock | `outdated`: When a thread goes outdated, see the code as it is now. | #69 | 6 |
| 6 | #70 Files | Open "Bump trailhead-ui for the new card styles", rail **Files changed**: **SUBMODULES** · `vendor/ui` · 4 files · `a3c5675..a0e6581`, the **Pointer change**. Ring the submodule group. `n` → `vendor/ui/Button.vue` (**File 2 of 5**), `n` → Card.vue. | **Inside the submodule** / A bump lists the files it changes | git-commit | `submodule`: Bump a submodule, and the files it changes are listed right there, ready to review. | #70 | 7 |
| 7 | Local review of `/tmp/trailhead` | Rail **Start a review** (+) → **Review local changes…**. The scene answers the folder picker with `/tmp/trailhead` (see Set up). Title strip reads **trailhead**; **File 1 of 2**: `src/lib/geo.ts` (+5, `routeLength`), then `n` → `src/routes/trips.ts` (+4, the 400 for a bad id). Button reads **Send comments**. | **Review before you push** / Uncommitted changes, like a PR | folder-git-2 | `local`: And review your own work before you push: pick a checkout, and its uncommitted changes open like a P R. | — | 8 |
| 8 | #64 Overview → Settings | `q`, open "Rate-limit the trips API", rail **Overview**: **General comments 1**, github-actions[bot]'s **Coverage report**. Ring it. Account menu → **Settings** → **Ignored commenters** → **Add commenter**, type `github-actions[bot]`, click **Add ignored commenter**, **Close**. Click **Refresh pull request**: **General comments 0**. | **Mute the bots** / **Ignored commenters** hides their comments | volume-x | `ignore`: Bots getting noisy? Add them to **Ignored commenters**, and their comments are gone. | #64 | 9 |
| 9 | Outro card | `d.intro('Free and <em>open source</em>', 'github.com/gitura-app/gitura · Linux, macOS, Windows · AGPL-3.0', [], 'Download from GitHub releases')` | (card) | — | `outro`: Gih-too-rah is free and open source, under the A G P L. Get it on GitHub. | — | 6 |

Spoken: 218 words over about 92 s.

### Tour for beat 1 (created by the tour agent with `start_review`)

`press/videos/demo/agent/run.sh 65 66 67` (store, offline, sync PR numbers from the seed output) plans **Offline trips stack**: stops `store` (#65, low), `offline` (#66, medium: "What to check" has the `at` and corrupt-entry questions; "Where to look" `web/lib/offline.ts:9–12`, `web/components/TripList.vue:10–15`) and `sync` (#67, low). It then waits up to 20 min for one question, answers it and exits. Answer on the check run: "loadOffline calls JSON.parse unguarded, and TripList.vue calls it inside the catch, so a corrupt entry throws out of onMounted and the list stays empty. Wrap the parse in try/catch in loadOffline, returning [] when it fails or trips isn't an array."

### Set up

- **Seed:** `python3 press/seed/seed.py --bot-comments --local` (demo server running, signed in as `gitura-dev`). It pushes `gitura-app/trailhead-ui` (2 commits, fixed dates so the SHAs never change), seeds 7 PRs on `gitura-app/trailhead`, pushes #69's second commit after its review (so viicslen's precision comment goes outdated), and clones `/tmp/trailhead` with two uncommitted edits plus a worktree `/tmp/trailhead-rate-limit` on `feat/rate-limit`. Wait ~1 min for the coverage comments (`github-actions[bot]`) before beat 8. Re-seed before any re-take of beats 1, 2, 4, 5 or 8 (verdicts, runs, viewed marks).
- **Tour agent:** start `agent/run.sh <store> <offline> <sync>` after the seed and before the beat-1 clip; `S.prep` deletes older tours first. Cut its thinking time in the edit.
- **Command (Settings → Commands, in `~/.local/share/gitura-demo/cfg/gitura/settings.toml`):** "Ask Claude Code" =
  `sh -c 'exec claude -p --no-session-persistence --tools Read,Grep,Glob --strict-mcp-config "$1" 2>/dev/null' claude "<the Evaluate template's context, then: This directory is a checkout of {{head_branch}}. Decide whether the comment is valid … Reply with VALID or INVALID on the first line, then two sentences of reasoning and the fix you would make as a diff of at most four lines. Nothing else. Do not change any files.>"`.
  Read-only built-in tools, no MCP servers. The `sh -c … 2>/dev/null` wrapper drops two stderr warnings this machine's Claude Code prints (an API-key notice and a proxy model notice); the prompt is passed as `$1`, so placeholders still land in one argument. It runs in the PR's checkout: **Project folders** is `/tmp/trailhead`, and gitura picks the clone's worktree on the PR's head branch, `/tmp/trailhead-rate-limit`.
- **Local review in server mode:** there is no folder dialog in Wails server mode (`OpenFolderPicker` fails with "file dialogs not available in server mode"), and `--local` is only read at startup. The beat-7 scene stubs the picker before the click and removes the stub after:
  ```js
  window.__origFetch ??= window.fetch;
  window.fetch = (u, o) => typeof o?.body === 'string' && o.body.includes('"methodID":1391561384') // OpenFolderPicker
    ? Promise.resolve(new Response('"/tmp/trailhead"', { headers: { 'Content-Type': 'application/json' } })) : window.__origFetch(u, o);
  ```
  `StartLocalReview` itself is real. The method ID comes from `frontend/src/bindings/gitura/internal/app/app.ts`; regenerate bindings and it may change.
- Dark theme, PR list on **List** with all three involvement chips on, **Hide test files** off, ignored commenters empty, window 1280×800. Open #64–#70 once each so diffs are cached (`S.warm`).

## 2. Feature clips (silent, 10–20 s, MP4 + GIF)

No cards, chip or voice; one caption each, a keycap on every shortcut. Each starts and ends on a still app frame.

### A. Agent-guided review (~18 s, #65–#67)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Guided review, stop 2 | Hold on the notes, **What to check**, **Where to look**. | **Agent-guided reviews** / A verdict at each stop; ask the agent why | bot | #66 | 5 |
| 2 | Same | Click **Request changes**; type the question; `Ctrl+Enter`. | (held) | — | #66 | 6 |
| 3 | Same | Cut the wait; the **Agent** answer appears under **Conversation**. `Alt+]` to stop 3. Hold. | (held) | — | #67 | 7 |

### B. Hand a comment to Claude Code (~15 s, #64)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Conversation, load balancer thread | Click **Run comment**; Run History opens with the spinner. | **Hand a comment to your agent** / **Run comment** · Claude Code in the PR's checkout | terminal | #64 | 5 |
| 2 | Run History | Cut the wait; expand **Ask Claude Code · exit 0**, hold on the verdict and diff. | (held) | — | #64 | 10 |

### C. Stacks as a tree (~12 s, #65–#67)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Pull requests, **List** | Hold 1.5 s. Click **Tree**. | **Stacked PRs, nested** / **Tree** puts each PR under the one it's based on | list-tree | — | 4 |
| 2 | Pull requests, **Tree** | Ring "stacked on #65", then "stacked on #66". Click **List**, hold. | (held) | — | #66, #67 | 8 |

### D. Keyboard review (~18 s, #68)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Files, File 1 of 6 | **Filter files** → **Hide test files**, `Escape`; "2 hidden". | **Review from the keyboard** / <code>n</code> next change · <code>v</code> mark viewed | keyboard | #68 | 5 |
| 2 | Files, Badge.vue → TripCard.vue | `n` ×4 through the changes. | (held) | — | #68 | 8 |
| 3 | Files, legacy.css | `v`; "1 of 6 viewed". Hold. | (held) | — | #68 | 5 |

### E. Outdated thread, code as it is now (~12 s, #69)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Conversation, thread 1 of 3 | `→` `→` to the **Outdated** thread. | **Outdated threads, current code** / **Show current code** | rotate-ccw-clock | #69 | 5 |
| 2 | Same | Click **Show current code**; hold, then **Show original diff**; hold. | (held) | — | #69 | 7 |

### F. Submodule bump (~12 s, #70)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Files, File 1 of 5 | Hold on **SUBMODULES** `vendor/ui` · 4 files and the pointer change. | **See inside a submodule bump** / Its changed files, in the same review | git-commit | #70 | 5 |
| 2 | Files | `n` → Button.vue, `n` → Card.vue. Hold. | (held) | — | #70 | 7 |

### G. Local changes (~12 s)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Pull requests | **Start a review** → **Review local changes…** (picker stubbed as in Set up). | **Review before you push** / Uncommitted changes, like a PR | folder-git-2 | — | 5 |
| 2 | Local review, trailhead | `n` to `src/routes/trips.ts`. Hold. | (held) | — | — | 7 |

### H. Ignored commenters (~15 s, #64)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Overview | Hold on github-actions[bot]'s **Coverage report**. | **Mute the bots** / Settings · **Ignored commenters** | volume-x | #64 | 4 |
| 2 | Settings | **Ignored commenters** → **Add commenter** → `github-actions[bot]` → add → **Close**. | (held) | — | — | 6 |
| 3 | Overview | **Refresh pull request**; **General comments 0**. Hold. | (held) | — | #64 | 5 |

### I. Threaded review comments (~16 s, #64)
| # | page/view | action | caption | icon | PR | s |
|---|---|---|---|---|---|---|
| 1 | Conversation, **Unresolved 1**, Thread 1 of 1 | Hold on the open thread: its diff hunk and the reply inline. | **Every thread, one at a time** / With its diff hunk and replies · <code>p</code> <code>n</code> to step | message-square | #64 | 4 |
| 2 | Conversation, **All 2** | Click **All**; `p` to the **Resolved** thread (Thread 1 of 2). Hold. | (held) | — | #64 | 5 |
| 3 | Same | `n` back to the open thread (Thread 2 of 2). Hold. | (held) | — | #64 | 5 |

Read-only: no reply or resolve. The outdated-thread ending is left to clip E.

No terminal clip: the honest candidate, `gitura --local` handing a checkout to the running app, doesn't work against the server-mode build (no single-instance hand-off there), and a clip of the desktop app would leave the sandbox.

### Set up
- Re-seed before A, B, D, E and H (verdicts, runs, viewed marks, the ignored list); remove `github-actions[bot]` from **Ignored commenters** and turn **Hide test files** off after D and H.
- A needs a fresh `agent/run.sh` against the new PR numbers.

## Flagged

- **Local review needs a stubbed picker** in server mode (see Set up). The cut hides the missing dialog; on the desktop the click opens a native folder chooser.
- **Ignored commenters apply only on the next PR load:** adding one in Settings leaves the open PR's comment on screen until **Refresh pull request** (or reopening). Beat 8 clicks Refresh; a live re-filter in the app would save that click.
- **Command stderr:** without the `sh -c … 2>/dev/null` wrapper, Run History shows this machine's Claude Code warnings (API-key and proxy model notices). The wrapper also hides real errors; a failed run still shows its exit code.
- **Run output varies per take** (wording, diff); it's a real `claude -p` run that loads your global Claude Code config, so check the output frame for anything personal before publishing.
- **On-screen paths and names:** `/tmp/trailhead`, `/tmp/trailhead-rate-limit` (Run in bar), the `viicslen` login (PR author, reviewer) and `gitura-dev`.
