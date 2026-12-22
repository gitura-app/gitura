---
name: demo-videos
description: Record branded demo videos and short feature clips of gitura — scripted scenes driving the app in Wails server mode in a browser tab, with captions, chapter cards and keycaps, cut and encoded with ffmpeg, plus a timed narration script and its Chatterbox voice-over. Use when asked to record, re-record, edit or rebuild a gitura demo, feature clip, GIF, walkthrough or screencast.
---

# Demo videos

A video is a set of **clips** recorded in a T3 preview tab while a **scene** (a JS function) drives the real app under a branded **overlay**, then cut and joined by `video.py`. A narrated video is built **audio-first**: the narration is written and voiced before recording, each scene waits on its spoken lines with `d.say('key')`, and every line, caption and click is logged with its time, so the voice-over lands on the frames it describes through any later re-cut.

| File | What it is |
| --- | --- |
| [`overlay.js`](overlay.js) | `window.__demo` API (captions, step chip, cards, keycaps, highlight ring, camera zoom, fake cursor, Lucide icons), the `__run` scene runner, `__fast` replays and the `card` / `chapterCard` scenes |
| [`video.py`](video.py) | `voice` the narration (line lengths before recording, the mixed track after `build`), `save` a clip, `offsets` / `strip` to pick cuts, `build` the videos (framed ones through Remotion), `gif` the feature clips, `frames` to check seams, `times` / `script` for the written script |
| [`tts.py`](tts.py) | The Chatterbox + Whisper worker `voice` runs in its own `uv` environment |
| [`remotion/`](remotion/src/Framed.tsx) | The `Framed` composition `build` renders for videos listed under `framed`: the app in a window on the card background, springing to full frame for cards |
| [`editing.md`](editing.md) | Changing a delivered video: which edits are a re-cut, a card re-shoot, a chapter re-take or a full re-record, and how to do each. Read it whenever the user asks for changes to an existing video |

Worked example: `press/videos/demo/` (the demo's `scenes.js`, `cuts.json` and narration) and `press/videos/clips/` (the feature clips). Read the demo's `scenes.js` before writing a new one.

## The two formats

- **Demo** (about 90 s, voice and music): intro card → 5–7 highlight beats, each a step chip plus one caption → outro card. Shows *what* gitura does for a reviewer.
- **Feature clips** (10–20 s each, silent, MP4 and GIF): one feature per clip, for creators to drop into their own videos. No cards, no narration, no step chip; at most one caption, and a keycap on every shortcut. Time beats with `d.sleep`, not `d.say`. Start and end on a still frame of the app so the GIF loops cleanly.

Captions: a bold line a viewer reads in one glance plus an optional sub line; hold each 3–5 s. Name UI exactly as the screen does (**Files**, **Conversation**, **Merge**) so the narration uses the same names, and show a shortcut as `<code>n</code>`.

## Steps

### 1. Storyboard

Read the feature's pages and components (`frontend/src/pages`, `frontend/src/components`) and its README section, then write the storyboard as a list of beats: page, action (click or shortcut), caption, sub line, icon, and the spoken line (demo only). Icons are the Lucide names in `overlay.js`'s `I` map; to add one, copy its `node` from `frontend/node_modules/@lucide/vue/dist/esm/icons/<name>.mjs` and keep the map small. **Done when** every beat names its page and action, and the user has approved which seeded PRs it uses.

### 2. Demo data

Record only the demo account `gitura-dev` against the public sandbox repo `gitura-app/trailhead`: its PRs are opened by your `gh` login with `gitura-dev` requested as reviewer, plus one PR by `gitura-dev` itself. `python3 press/seed/seed.py` (needs `just demo-server` running and signed in) closes the open PRs, force-pushes every branch back to its start and reopens them with their seeded reviews; the PRs and their content live in `press/seed/project.py`. Each run opens new PR numbers, so read them from its output. Run it before each clip that depends on the starting state. It reads the `gitura-dev` token from the demo server's database, so sign in there first. **Done when** the app's PR list shows only the eight sandbox PRs.

Beats that need an agent use stand-ins pointed at the demo server: `press/videos/demo/agent/run.sh <PR numbers>` runs `claude -p` for a guided review, and `python3 press/videos/agent.py grill|inbox|reset` opens a design grill, posts an inbox decision, or clears both, deterministically. Sign the MCP bridge in once with `~/.local/share/gitura-demo/gitura-server mcp login --server http://localhost:9311`, and always pass `--server http://localhost:9311`: a `GITURA_SERVER` in your shell points at your real server. The server build has no **Run comment** or **Review local changes** (desktop only), so it can't record them.

### 2b. Write and voice the narration (demo only)

Write `<work-dir>/<title>.narration.json` before recording: one entry per spoken beat, keyed by the name the scene passes to `d.say()` (format in `video.py`'s docstring). The narration is a voice-over, not a read-out of the captions: say what a presenter would say over that moment, in different words when that sounds better, and leave out what the screen already shows clearly (file names, line counts). Name UI as the screen spells it, in bold.

What keeps it from sounding like a feature list:

- Open on the viewer's problem, not the product's name ("Your agents write code faster than you can review it."), and name the product after it.
- Tell one story: one reviewer working through one stack, each beat following from the last ("Say an agent just opened…", "Now, the code.", "And it's not just other people's code."), rather than a run of "Do X, and Y happens".
- Vary sentence length: a short question or fragment next to a longer sentence. Use contractions, as a person talking would.

Write for the ear: `voice` strips the bold and reads `→` as "then", but spell out anything else a narrator wouldn't say as written ("P R" or "pull request", "G U I"). Phrasing comes from punctuation (commas, `?`, `!`, a colon before a payoff). `[pause]` (0.6 s) or `[pause 1.3]` inserts real silence; the line is voiced as one take and cut at the pause, so use it only between sentences: after a title, before a payoff, or to land a phrase on a click ("…the next change. [pause 1.3] Press **n**."). Give cards a livelier read with `"voice": {"exaggeration": 0.55}`; much above 0.6 starts to mispronounce.

Then run `python3 video.py voice <work-dir>`. It voices every line with [Chatterbox](tts.py) on the local GPU and writes each line's length to `<work-dir>/__voice.js`, which the scenes wait on. Chatterbox at `VOICE` in `video.py` passed a listening test where plain TTS sounded artificial and OpenAI's voices read too slowly, so don't swap the engine or settings without a fresh A/B. It needs `uv` and an NVIDIA GPU (about 5 GB of VRAM); the first run downloads its environment and models. Each line is voiced as one take, so its sentences share one delivery, and cut at its pauses with Whisper's word timings. Each take is transcribed back and re-rolled, up to six times, when a word comes out wrong, its pace is clearly off the target syllables a second (more than 1.2 either way: smaller swings are the natural variation that keeps a read human), or a statement ends on a rising pitch (Chatterbox tends to end lists like a question). Lines are cached in `<work-dir>/voice/` by text, settings and reference voice, so a reworded line regenerates alone.

Without a reference, every video gets Chatterbox's stock voice. Put a 10–20 s recording of the voice to clone at `<work-dir>/voice-ref.wav`: one speaker, clean mono speech read at the pace and tone you want, no music or room echo. Use only a voice whose owner agreed to it, or a sample whose licence allows cloning. Changing it re-voices every line, and every line's length changes with it, so do it before recording. **Done when** `voice` prints no `⚠` lines: reword a line it still mis-hears, paces wrongly or ends rising after six takes: break a run of short words with a comma, or end a list on a short closing clause. Deleting a clip from `voice/` re-rolls just that line.

### 3. Set up the tab

1. Run `just demo-server` in the background. It runs the server build (`gitura serve`, port 9312) with its own database and `APP_KEY` under `$GITURA_DEMO_HOME`, behind Vite at **http://localhost:9311**, which serves `frontend/public/` live. Sign in there as `gitura-dev` once; the session survives restarts. It needs `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET` in `.env`: a GitHub OAuth App with `http://localhost:9311/auth/github/callback` as its callback URL. Never record `just dev` or your own account: it shows your repos.
2. Copy `overlay.js`, your scenes file and `<work-dir>/__voice.js` (demo only) into `frontend/public/` as `__demo.js`, `__scenes.js` and `__voice.js`. `frontend/public/` must be gitignored: check with `git check-ignore frontend/public/__demo.js`, and stop and tell the user if it prints nothing. Copy `__voice.js` again after every `voice` run that changed a line.
3. `preview_open` http://localhost:9311 at a 1280×800 viewport and reuse that one tab throughout. Pick the theme in Settings once and keep it for every clip of a video.
4. After every full page load, inject the files and wait for fonts (drop `'__voice.js'` for feature clips):
   ```js
   (async()=>{for(const f of ['__demo.js','__scenes.js','__voice.js']) eval(await (await fetch('/'+f+'?'+Date.now())).text()); await document.fonts.ready; return Object.keys(__S)})()
   ```

**Done when** that returns your scene names.

### 4. Write and dry-run the scenes

Write scenes in your scenes file as `(() => { const S = window.__S; S.ch4 = async (d, L) => { … }; })()`. `d` is the overlay API; `L('label')` records progress you can poll. Give the demo one scene per beat group and each feature clip its own scene: a scene is what [editing.md](editing.md) re-takes alone, and a recording plays several with `__run(['files', 'comment', …])`. gitura is a single-page app, so a clip rarely needs a full page load; when one happens the overlay dies with the page, and the next clip re-injects and continues.

Drive shortcuts with `d.key('n')` or `d.key({ key: 'M', ctrlKey: true, shiftKey: true })`: it shows a keycap and dispatches the keydown on the focused element, which gitura's window listeners receive. Click with `d.click('text=Files')` or a selector.

Move the camera with `d.zoom(q, scale)`: it eases the whole app (dialogs included) toward an element and resolves when it lands; `d.zoom()` eases back out. Zoom in where the viewer must read something small (a comment, a run's output, a row of the tree), at 1.3–1.7, at most once per beat, and inside the beat's existing hold rather than adding time. Zoom out before the scene navigates or opens the next view; cards reset it on their own. The cursor and ring follow the camera, and the cursor travels on a curved, eased path whose duration scales with distance.

Time every demo beat by its line, not by a sleep: `const v = d.say('files');` starts the line and resolves when it ends, so start it, do the clicks it describes, then `await v` (or `Promise.all([v, d.sleep(1500)])` to keep a highlight up for a minimum). A `d.say()` with no voiced line throws. Do loads **before** a line, never under it: open the PR, wait for the diff, then `d.say()` over the result. `build` can then cut the dead load, and it never cuts inside a spoken line.

When a later step depends on GitHub (a posted comment, a submitted review, a merge), wait for its result (`d.need('…')`) rather than a fixed sleep: `window.__fast = true` replays scenes off camera with every wait capped at 1 s, and a sleep-only wait can outrun the API.

Run each scene with `__run('files')`, then poll every ~14 s with `(async()=>{await new Promise(r=>setTimeout(r,14000)); return [location.pathname, __scene, __log.join(',')]})()` (`preview_evaluate` times out at 15 s). Re-seed between dry runs that change PR state. **Done when** every clip ends with `__scene === 'done'` and a `preview_snapshot` of each beat looks right.

### 5. Record

Per clip, in order:

1. Re-seed if the clip depends on it, navigate to the clip's start view, and inject (step 3.4).
2. If the scene opens on a card, pre-show it (call the same `d.intro(…)`) so the first frame is branded. Then `localStorage.removeItem('__caps')`.
3. `preview_recording_start` and note `startedAt`. Wait ~0.8 s, `__run(['<scene>', …], …args)`, and poll until `done`. `__run` first flashes a magenta square in the top-left corner for 0.3 s: the recording's first frame lags `startedAt` by 0.5–1.1 s, and `save` finds the flash to shift the clip's log onto the video's clock.
4. `preview_recording_stop`, read the log with `(()=>{const c=localStorage.__caps; localStorage.removeItem('__caps'); return c})()`, and save both:
   ```bash
   python3 video.py save <work-dir> <clip> <recording-path> <startedAt> <<'EOF'
   <the __caps JSON>
   EOF
   ```

Before recording, open every PR the clip shows once, so its diff is cached: a first GitHub fetch can take several seconds, and `d.need` gives up after 45 s. When a take fails partway, `save` it anyway, cut it before the failing chapter's card, and re-take from that chapter ([editing.md](editing.md)).

**Done when** `video.py save` has printed every clip with a caption count matching its scene and a "first frame … late, log shifted" line.

### 6. Cut and build

Write `<work-dir>/cuts.json` (format in `video.py`'s docstring), one entry per video, including one per feature clip. Pick cut points with `video.py offsets <dir> <clip>` and confirm each one on `video.py strip <dir> <clip> <start> <length>` (read the PNG): a pre-shown card replays its entrance when the scene re-calls it, so start just before that replay but after the sync flash's last frame, which `offsets` prints (it can stay on screen up to a second past its logged 0.3 s); end just after the last action. Cut only between spoken lines: the voice plays from each line's logged start, so a cut inside a line shifts everything after it.

- Split a clip into two parts around dead waits a freeze cut misses (a spinner while a PR loads). The 0.4 s crossfade hides the seam.
- Treat each `voice` silence warning as a load to find with `strip` and cut. A line logged up to 1.5 s before a part's start plays from that start, so a part may begin just after its first line is logged.
- `build` already shortens still holds over 6 s to 5 s, except where a line is playing.

Add the demo's title to a top-level `"framed": ["<title>"]` in `cuts.json` (not the feature clips: creators frame those themselves). `build` then renders it through [`remotion/`](remotion/src/Framed.tsx): the app in a rounded, shadowed window on the card background, springing to full frame (with motion blur) for each card and chapter, from the `card`/`chapter` log rows to the `stage` row `hideStage()` logs. It needs Node; the first run installs the project and downloads Remotion's headless Chrome. A 90 s render takes about a minute and a half; a failed render (Chrome's `ERR_NETWORK_CHANGED`) just needs re-running.

`python3 video.py build <dir>` writes `<title>.mp4` (1920×1200) and `<title>-small.mp4` (1440×900); a portrait recording (the Phone clip, 780×1688) keeps its own shape, at its size and three-quarters of it. For each feature clip, `python3 video.py gif <dir> <title>…` then writes `<title>.gif` (960 px wide, or half the width of a portrait clip; 15 fps); keep each under about 10 MB by trimming the clip, not by lowering the frame rate. **Done when** `color_range=tv` prints for both MP4s and you have looked at a frame on each side of every seam.

### 7. Check the videos

`python3 video.py frames <dir> <title>` writes `<title>.frames.png` with both sides of every seam; add seconds (`frames <dir> <title> 42.5 61`) for any other moment, such as each outline and the outro. Check for: anything outside the sandbox repo or the demo account, a dev error toast, a ring or caption covering what it explains, and the step chip naming the right step. **Done when** every seam has been viewed.

### 8. Mix the voice-over and write the script (demo only)

Run `python3 video.py voice <dir>` again after every `build`: it places each line at its logged time and writes `<title>.mp4` / `-small.mp4` with the voice (through a light broadcast chain, `VOICE_FX`: low cut, presence, de-esser, gentle compression and a short room), a click on every mouse click, a softer thock on every keypress, a whoosh under every card, and faint room tone under the silences. Each sound varies a little in pitch and level per event. Real recordings beat the synthesised fallbacks: put CC0 samples in `<work-dir>/sfx/` as `click*`, `key*` and `whoosh*` (several of each to rotate through, e.g. from Kenney's CC0 UI audio pack), trimmed to start on the transient. With a `music.*` file in the work dir it also writes `<title>-music.mp4` / `-music-small.mp4`, where the music loops to the video's length, fades in and out, and ducks under the voice. Pick a track viewers won't recognise as stock: the first demo used Kevin MacLeod's "Easy Lemon", one of the most-used free tracks online, and it read as generic. Choose one whose licence allows this use and credit it as that licence asks, wherever the video is published, including the release notes (for a CC BY track: "Music: <title> by <artist> (<source>), CC BY 4.0").

Then `python3 video.py script <dir>` writes `<title>-script.md`, the narration on the final clock for reviewers. **Done when** `voice` prints no `⚠`: a silence over 3 s needs a cut, or a line over it (lengthening the line before it into the gap needs no re-take, since the scene already holds there), and a line running into the next needs shortening (or a re-take of that beat, since the scene held for the old length).

### 9. Deliver and clean up

The work dir is `press/videos/<work-dir>`; keep it there, since every later edit starts from it. Its media are not committed: the finished MP4s and GIFs are attached to a GitHub release, when the user asks. Then delete `frontend/public/__demo.js`, `__scenes.js` and `__voice.js`, stop `just demo-server`, close the preview tab, and run the `press/seed` reset.

## Branding

The overlay carries the house look; keep it when extending it:

- Colours are gitura's zinc theme and the logo's emerald. Emerald `#10b981` (`--color-wow-1`) is reserved for the highlight ring and click ripple on app frames, the two things the eye must find; nothing else on an app frame is coloured.
- Captions, the step chip and keycaps are solid zinc-900 (`#18181b`) with zinc-50 text, so they read over both the dark and the light theme. No gradients on them.
- The gradient lives only on full-screen cards and, in a framed video, the background around the app window: zinc-800 → zinc-950 with an emerald glow (`#34d399`, the logo's dot), where the emerald also marks numbers, kickers and `<em>` in titles.
- Type: Inter for headings, captions and body; JetBrains Mono for chapter numbers, kickers, keycaps and `<code>`. Both ship with the app, so the overlay needs no font loading. Cards carry the logo (`frontend/src/assets/images/logo.svg`, inlined in `overlay.js`) next to the "gitura" wordmark set in Inter; update both together if the logo changes.

## Gotchas

**Recording**

- The recorder writes full-range video; `video.py` converts to limited-range bt709. Skipping that makes every screen look washed out.
- gitura's own title strip and window buttons render in the tab too. That is fine: the frame looks like the desktop window. Don't click the window buttons.
- The dialog backdrop (`bg-black/60`) greys out whole frames. The overlay lightens `[data-slot=dialog-overlay]` and `[data-slot=sheet-overlay]`; keep that rule if dialogs change.
- `d.zoom` transforms `<body>` and mounts the overlay on `<html>` so it stays unscaled. A popover opened while zoomed is untested: zoom out first. `waitText`/`need` don't see overlay text (captions).
- `d.ring(el)` follows its element through scrolls and reflows; `d.ringRect(rect)` is a fixed box, so keep it for areas on a view that will not move.
- Look elements up and throw when they're missing (`el || (() => { throw new Error('PR not found') })()`); a silent fallback clicks the wrong PR on camera.
- Typing into an input with `d.type` sets the value through the native setter and fires `input`, which Vue's `v-model` picks up. Vim keys ignore keys typed into a field, so press `Esc` (`d.key('Escape')`) before the next shortcut.

**Build**

- When waiting for one build from the shell, poll by PID: `pgrep -f "build …"` matches the polling command itself and loops forever, and `pkill -f` kills your own shell.
