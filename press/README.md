# gitura Media Kit

Everything you need to show gitura in a video, a post or a talk. gitura is a free, open-source desktop app for reviewing GitHub pull requests, built for code review in the agent era.

- Website: <https://gitura-app.github.io>
- Source: <https://github.com/gitura-app/gitura> (AGPL-3.0)
- Download: [latest release](https://github.com/gitura-app/gitura/releases/latest) for Linux, macOS and Windows, or `nix run github:gitura-app/gitura`

## Use It Freely

You can use the videos, GIFs, screenshots and logos here in any video, stream, post or article about gitura, with no need to ask. Two requests:

- If you publish the demo video with its music, credit the track: "Music: Easy Lemon by Kevin MacLeod (incompetech.com), CC BY 4.0".
- Keep the logo as it is: no recolouring, stretching or added effects.

A link to <https://gitura-app.github.io> helps people find it. gitura is a community project, so please don't present it as made or endorsed by GitHub.

## Talking Points

What gitura adds to reviewing on github.com:

- **Agent-guided reviews.** An AI agent plans a review across several PRs (and local changes) in merge order, with notes and questions at each stop. You record a verdict per stop, ask why, and the agent answers next to the diff. It connects as an MCP server: `claude mcp add gitura -- gitura mcp`.
- **Send a comment to your coding agent.** **Run comment** pipes a review comment into any command line tool, such as Claude Code, and streams its output in the app.
- **Stacked PRs as a tree.** Each PR nests under the one whose branch it builds on.
- **One thread at a time.** **Conversation** steps through review threads, each with its diff hunk and replies.
- **Keyboard review.** `n` walks every change and on into the next file, `v` marks a file viewed and moves on, test files can be hidden, and vim keys are on by default.
- **Outdated threads, current code.** Switch an outdated thread to the code as it is now at the PR head.
- **Submodule bumps, opened up.** A bumped submodule's own changed files are listed for review.
- **Local changes.** Review a checkout's uncommitted work in the same diff view before you push.
- **Mute the bots.** **Ignored commenters** hides CI and bot noise by username.

Say it "gih-TOO-rah": git plus *litura*, Latin for a correction. Always lowercase.

## Videos

All are 16:10, recorded from the real app against a public sample repo ([gitura-app/trailhead](https://github.com/gitura-app/trailhead)). Agent answers on screen are real.

| Video | Length | Files |
| --- | --- | --- |
| Demo, voice and music | 1:37 | [MP4 1440×900](https://gitura-app.github.io/media/gitura-Demo.mp4) |
| Agent-guided review | 18 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-GuidedReview-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-GuidedReview.gif) |
| Run a comment through Claude Code | 19 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-RunComment-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-RunComment.gif) |
| Stacked PRs as a tree | 12 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-StackTree-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-StackTree.gif) |
| Threaded review comments | 16 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-Conversation-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-Conversation.gif) |
| Keyboard review | 17 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-Keyboard-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-Keyboard.gif) |
| Outdated thread, current code | 13 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-OutdatedThread-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-OutdatedThread.gif) |
| Submodule bump | 11 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-Submodule-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-Submodule.gif) |
| Local changes | 12 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-LocalChanges-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-LocalChanges.gif) |
| Ignored commenters | 18 s | [MP4](https://gitura-app.github.io/media/clips/gitura-Clip-IgnoredCommenters-small.mp4) · [GIF](https://gitura-app.github.io/media/clips/gitura-Clip-IgnoredCommenters.gif) |

The clips are silent and loop cleanly, so you can talk over them.

## Screenshots

In [`screenshots/`](screenshots), 3200×2000 (a 1600×1000 window at 2x), dark theme unless the name says light:

| File | Shows |
| --- | --- |
| `review-dark.png`, `review-light.png` | Files: side-by-side diff with connectors and changed words marked |
| `guided-review-dark.png` | An agent-guided review at its second stop |
| `conversation-dark.png`, `conversation-light.png` | Conversation: one thread with its hunk and replies |
| `stack-tree-dark.png`, `stack-tree-light.png` | The PR list as a tree of stacked PRs |
| `run-comment-dark.png` | Output of a review comment run through Claude Code |
| `submodule-dark.png` | A submodule bump with its changed files |
| `local-review-dark.png` | A review of uncommitted local changes |
| `settings-dark.png` | Settings, on the commands you can run on a comment |

## Brand

In [`brand/`](brand):

- `logo/gitura-mark.svg` and PNGs at 128 to 1024 px: the app icon.
- `logo/gitura-lockup-dark.*` (for dark backgrounds) and `logo/gitura-lockup-light.*`: the mark with the wordmark.
- `logo/gitura-avatar.png`: square, made for circular crops.
- `social-card.png`: 1280×640 link preview.
- [`colors.md`](brand/colors.md): colours and fonts (Inter and JetBrains Mono).

## Facts

| | |
| --- | --- |
| Platforms | Linux, macOS, Windows |
| Price | Free |
| Licence | AGPL-3.0 |
| Built with | Go, Wails, Vue |
| Sign-in | GitHub OAuth device flow; the token stays in the OS keychain |
| Agents | MCP server (`gitura mcp`) and the [`gitura-guided-review`](../skills/gitura-guided-review/SKILL.md) skill |

## For Maintainers

The videos are scripted and re-recordable. [`videos/storyboard.md`](videos/storyboard.md) has the beats, and the `demo-videos` skill (`.agents/skills/demo-videos/`) has the method. `just demo-server` runs the app in a browser tab under a demo account, and [`seed/seed.py`](seed/seed.py) resets the sample repos. Rendered videos are not in git: they live on the website and in releases.
