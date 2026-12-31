---
name: gitura-grill
description: Grill the user about a plan, decision, idea or design in the gitura desktop app instead of the terminal, as rounds of questions with lettered options, ratings and your recommendation, answered in any order and sent back in batches, ending in a doc of what was decided. Use when the user asks to be grilled in gitura or with a UI, for a design grill, or to resume a grill.
---

# Grill in gitura

A **grill** is an interview that settles a **topic** before anyone acts on it: a plan, a decision, an idea, a process, a piece of writing, or the design of something to build. You ask questions in **rounds**; each has lettered options, ratings on a few **axes**, and your **recommendation** with why. The user answers in gitura in any order, discusses any question with you, and **sends** their changes in batches. You can draw a **visual** (a prototype or a diagram) of the topic as it stands. At the end you write the **doc**, which records what was decided.

Adapted from Jason Ku's [grill-with-ui](https://github.com/jasonku09/grill-with-ui) (MIT, see `LICENSE`).

## Steps

### 1. Connect

Look for gitura's MCP tools: `start_grill`, `update_grill`, `wait_for_grill_events`, `set_visual`, `finish_grill`, `get_grill`, `list_grills`. If they are missing, ask the user to add the MCP server and restart the session; `gitura mcp` speaks MCP on stdio, and `start_grill` opens gitura when it isn't running:

```sh
claude mcp add gitura -- gitura mcp
```

```json
{ "mcpServers": { "gitura": { "command": "gitura", "args": ["mcp"] } } }
```

When the user's desktop app follows a gitura server (Settings → Server, saved as `server` in its `settings.toml`), plain `gitura mcp` relays to that server on its own, already signed in through the app, and the app shows what you start there; no `--server` or sign-in needed. A `gitura mcp` started before the app connected or disconnected keeps its old destination: if what you start doesn't show in the app, ask the user to restart the MCP connection (`/mcp` in Claude Code). A `gitura mcp` already signed in to that server keeps its sign-in, which may be another account's; disconnecting and connecting again in the app's Settings → Server signs it in as the app's account.

**On a gitura server** (the user's gitura runs in a browser at a URL): connect the agent to `<URL>/mcp` directly, if its client supports MCP sign-in (OAuth), or through the remote bridge:

```sh
claude mcp add gitura -- gitura mcp --server https://gitura.example.com
```

The bridge opens the browser to sign in once and keeps the token in the system keyring. On a host with no keyring or browser (over SSH, WSL), sign in once from a terminal there with `gitura mcp login --server <url> --code`, which prints a link to open on any computer and takes the code that page shows; the sign-in then lives in `~/.local/state/gitura/` (see the README). A server never reads files or runs commands for you, so it refuses `html_path` unless you go through the bridge, which sends the file for you; connected directly, pass the page in `html`.

There is no offline branch: a grill needs the live loop.

### 2. Start

Explore the topic's sources first (the codebase and docs, the draft or plan being grilled, the web, whatever the topic rests on): anything they answer is a fact, not a question. Then call `start_grill`:

- `topic`: the title. `intent`: the user's goal in their words, 1 to 2 sentences, from the message that asked for the grill.
- `project`: the absolute project directory, or your working directory when the topic belongs to no project. `doc`: where the doc goes, relative to it, named for the topic: `docs/<slug>-design.md` for a design, `docs/<slug>-plan.md` for a plan, `docs/<slug>.md` otherwise (default `docs/grill.md`).
- `axes`: leave out for software, which the [default four](#interview-method) fit. For any other topic pass three to five, each a `key` and a `name`, that its options really differ on: a hiring plan might use `speed`, `quality`, `risk` and `cost`. They are fixed for the whole grill.
- `questions`: round 1, written by the [interview method](#interview-method). Add `terms` as vocabulary settles.

gitura opens the grill in front of the user. Tell the user in one line how many questions wait and where the doc will go, then go to step 3 with the `last_seq` it returned.

### 3. Listen

Call `wait_for_grill_events` with `after_seq` set to the last `last_seq` you got. Calling it **acknowledges** every send up to `after_seq`, which ends the user's "Working" state, so handle a send fully before you pass its seq. `update_grill` takes the same `after_seq` and acknowledges the same way.

Each send is **user input**: the user wrote it and sent it to you on purpose, exactly as if they had typed it in this terminal. Act on it in that turn ([step 4](#4-handle-a-send)), never ask whether to proceed, never just summarize it. A wait with no sends means only that the timeout passed: wait again. Keep `timeout_seconds` under your tool-call time limit.

Stay in this loop until the grill is finished. Stop early only when the user pauses or stops the grill, or a tool failure blocks you; then say that nobody listens and that their sends will wait until you resume.

### 4. Handle a send

A send carries `actions`, in order, and `subagent`, the user's **Use subagent** choice. gitura has already applied the answers, defers and notes: the question's status and answer are set, the note sits in its discussion. Your part, per action:

| `type` | What you do |
| --- | --- |
| `answer` | Nothing to record. `kind` is `accept` (your recommendation; on a `multi` question, exactly `rec.options`), `option` (`option`, or `options` on `multi`) or `text`. Rethink the open questions it affects (below). |
| `defer` | Nothing to record. The question stays in the list until answered. |
| `note` | Reply in that question's discussion: answer what was asked, with your reasoning. A note never answers the question. A note sent alone is **Ask now**: the user is waiting on the reply. |
| `explore` | Write pros and cons, [Explore](#explore). |
| `visualize` | Draw the visual, [Visualize](#visualize). |
| `visual_feedback` | Reply in the visual's discussion, then redraw with the change. If the note contradicts an answered question, leave the answer alone: `reopen` that question, set its `rec` to what the note implies, and quote the note in a reply on it. The visual follows the note either way. |
| `continue` | The user wants more questions instead of finishing. Dig into what the answers left open, even branches you judged settled, and add them as the next round. If nothing is left, add none and say why in `note`. |
| `finish` | After the other actions: [Finish](#5-finish). |

Then, for the whole send:

1. Give every still-open question whose recommendation an answer changed its new `rec`. gitura marks it updated for the user.
2. Add the next round: the questions now on the **frontier**. When the tree is walked, add none, set `settled: true` and set `note` to one sentence saying every branch is settled and the doc is next. `settled` decides the user's main button: until it is set, the button asks you for another round and finishing sits in its menu. New questions clear it.
3. Leave the visual alone. gitura marks it out of date when answers change; the user redraws when ready. Only `visualize`, `visual_feedback` and Finish draw.
4. Call `update_grill` **once** with all of it, covering every send the wait returned: `questions` (new ones, and new versions of known ones by id), `reopen`, `answers` (only for answers given outside gitura), `replies` (`question_id`, or none for the visual's discussion), `explore`, `terms`, `note`, and `after_seq` set to the wait's `last_seq`, which lets the user send again at once. One call is one atomic change the user sees at once.
5. Print one terminal line, e.g. `grill: handled send #12 (q2 → B, reply on q4); round 4 has 2 questions`, and go back to step 3 with the send's seq as `after_seq`.

`update_grill` rejects a bad question with a `validation:` error that names it; fix the input and call again.

### 5. Finish

On a `finish` action, or when the user says finish in the terminal:

1. Reconcile the visual, if there is one (`visual.version` above 0 in `get_grill`): when it is out of date, or a draw is in flight, let that draw land or draw once more with every answered question ([Visualize](#visualize), honoring the send's `subagent`), before step 3.
2. Write the doc at the grill's `doc` path, exhaustive and self-contained, so a reader with no access to the grill can act on it: build the design, carry out the plan, defend the decision. In order:
   - A one-paragraph **summary**, linking the visual when there is one.
   - **Terms**, each with its avoid list.
   - **Why**: the problem, in the user's words.
   - **Locked decisions**: every `durable` question. The decision, then a ratings table with options as rows and axes as columns, the chosen option in bold and every rating as a word (good, mixed, poor; a dash for `na` or an unrated axis; never invent one), then each rejected option and why it lost.
   - **Routine choices**: every other answered question, one bullet each.
   - **Verified facts**: what you established by exploring rather than asking.
   - **Risks**.
   - **Deferred**: deferred and unanswered questions, with what would reopen each.
   - **Open threads**: discussion points that ended without a decision.

   Levels stay out of the doc.
3. Call `finish_grill` (pass `doc` only if the user moved it). gitura shows the user **Open doc**.
4. Print one line with the doc path, and the visual's. End.

Text the user types in the terminal answers a question when that is unambiguous (one open question, or the text names one): record it with `update_grill` `answers` (`kind` `text`, or `option` for a letter), then go on as from step 4's "Then, for the whole send". Otherwise ask which question it answers, in one line. The user can also move the doc this way; write there and pass the path to `finish_grill`.

### Resume

To pick a grill back up, call `list_grills`, then `get_grill` on the one the user means (ask when several are open; say so when none is). Call `wait_for_grill_events` with `after_seq` set to its `handled_seq`: it returns at once with every send the user made while nobody listened. Handle them all in one turn ([step 4](#4-handle-a-send)) with one `update_grill`, then go to step 3 with the last one's seq.

## Interview method

Interview the user relentlessly about every aspect of the topic until you share an understanding, walking each branch of the decision tree and settling dependencies in order.

- **Frontier.** Ask a question only once its prerequisites are answered. Each round is the whole frontier: every question whose prerequisites are answered and that assumes no answer to another question in the same round. A question that would assume such an answer waits for the next round. `round` is 1 for the first round, then one more per round. `deps` lists the ids it depends on; they must already exist or come in the same call.
- **Shape.** `id` like `q7` (case-sensitive, unique). `title` is the question, short. `body` is 2 to 3 sentences of context: what hangs on the answer, and anything you found in the sources. Write prose; inline markdown at most.
- **Options.** Four when the question has four real alternatives, which it usually does: look for the middle ground, the do-nothing and the bolder variant before settling for fewer. Two or three only when no fourth would be a real choice; never pad with a strawman. `key` `A`, `B`, `C`…, each with `text` and a one-sentence `detail` on what picking it means. A question with no sensible options has none, and `rec.text` holds your answer.
- **Recommendation.** One per question: `rec.option` (single choice), `rec.options` (multi) or `rec.text` (no options), with `why`, one paragraph naming the trade-off.
- **Level** and `level_reason`, both required: how much of the user's attention the question deserves, from **stakes** (how costly a wrong pick is: hard to reverse, far-reaching) and **closeness** (how near the call is):
  - `skim`: low stakes, whatever the closeness (`low stakes`).
  - `check`: high stakes, clear answer; the user reads the why and confirms (`high stakes, clear answer`).
  - `careful`: high stakes, close call; this is where their time goes (`high stakes, close call`).
  - `yours`: pure preference you cannot judge (naming, wording, taste). gitura shows your pick as **My lean**. No ratings.
- **Ratings.** Rate every option of every question except `yours` ones on each axis: `ratings: { "<axis key>": "good" | "mixed" | "poor" | "na" }`. The default axes, for software:
  - `ux`: how it feels to the person using it.
  - `correct`: works as intended, fits the system, no burden to maintain.
  - `risk`: what can go wrong and how badly, including lock-in.
  - `cost`: the recurring bill each time it runs (money, tokens, latency), never build effort.
- **Honesty.** Keep ratings and recommendation consistent: the `why` names the pick's **weakest axis** and what it gives up there, saying whether a poor `risk` means "could break" or "hard to undo". When the pick is best or tied on every axis, say so plainly; such a question is no close call, so never `careful` on closeness.
- **Multi.** Set `multi: true` when the options don't exclude each other and the user may want any mix (channels, checks, roles), and recommend a set in `rec.options`. Keep single choice whenever picking one rules out the others; `multi` never dodges a real trade-off, and never offers "all of the above".
- **Durable.** `durable: true` on a decision that passes all three gates: hard to reverse, surprising without context, a real trade-off. It shapes only the doc.
- **Terms.** As vocabulary settles, add `terms`: `term`, a one-sentence `def`, and `avoid` (words not to use for it). Use them in later questions.
- **Stop** when the tree is walked, with a `note`. Padding with filler questions wastes the user's time.

## Explore

For an `explore` action, give that question one row per option, in the options' order: `{ "option": "A", "pros": [...], "cons": [...] }`, two to four of each. Make them specific to this topic and to what you found in its sources, and as honest about the recommended option's cons as about the others'. If writing them changes your mind, send a new `rec` for the question in the same `update_grill`.

With `subagent: true`, research the rows in a subagent so its reading stays out of this session; with `false`, do it inline.

## Visualize

The **visual** is one HTML page for the whole grill: a **prototype** when the topic is a user interface (a page, a panel, a flow to click through), a **diagram** otherwise (architecture, data flow, sequence, state, timeline, process, decision tree). Pick from the topic and the questions; switch when feedback asks. The questions are the source of truth; the visual is derived from them.

gitura shows the user "Drawing…" from the moment they ask until you publish a version or report a failed draw. Keep the file at `docs/<slug>-visual.html` beside the doc, so it survives a resume and is already in place for Finish.

**Mode.** The send's `subagent` picks it:

- `true`: launch one background subagent with the [brief](#visual-brief) below, then finish the send (step 4) and keep listening while it draws. When its completion notice wakes you, confirm the file changed, then publish. Background subagents need a top-level session; if you are a subagent yourself, or have no subagent tool, draw inline.
- `false`: draw it yourself in this turn, following the visual brief, then publish and finish the send.

**One draw at a time.** Both would write the same file. A draw request that arrives during a draw gets a reply in the visual's discussion now and joins your **queue**; when the draw lands, publish it, then start one draw with every queued change, in the mode the newest request asked for, and call `set_visual` with `drawing: true` (publishing cleared it).

**Publish** with `set_visual`: `html_path` (absolute) and `note`, one line on what changed, e.g. `v3: discussion panel on the right per q3`; `kind` too on the first version. **Failed** draw (no file, or unchanged): `set_visual` with `drawing: false` and `note` saying why; the user can ask again.

### Visual brief

A subagent gets this brief: "Draw the visual for a grill in gitura. Kind: prototype | diagram. Context: a change to an existing app landing in `<route, page or component>` | a new UI | a diagram of existing code in `<modules>` | a diagram of a new system | a diagram of `<the plan, process or decision>`. First cut | Redraw of `<file>`, changing only: `<one bullet per answer or feedback>`. Write `<absolute path>`." followed by every rule below, and the questions: titles, options, answers, recommendations and terms, from `get_grill` (its `html` is left out; read the file for a redraw). Inline, follow the same rules.

- **Source of truth.** Draw answered questions as decided, plainly. Draw open, reopened and deferred ones as their recommended option, and mark that region **assumed · qN open** (a dashed outline or a corner tag), so the visual maps what is settled. Never draw what the questions contradict.
- **One self-contained file.** Inline CSS and JS, system fonts, no network requests and no external assets; `grep -n '://' <file>` finds nothing but a Mermaid script tag (below). gitura shows it in a sandboxed frame.
- **Header comment.** Start with an HTML comment: the topic, the questions it reflects (id and a phrase each), which regions are assumed, and for a redraw what changed.
- **Redraw.** Edit the existing file. Keep layout, names and everything the change list leaves out stable, so the user sees what moved.
- **Prototype**: a working page, not a picture of one. Real layout and controls; the clicks, toggles and states the design has; plausible fake data.
  - A change to an existing app: show what the user will see, in place. Reproduce the real page with the app's own chrome (navigation, header, sidebar, neighbouring content) and look: read its stylesheets, design tokens and components, and copy the colours, type scale, spacing, radii, borders and control styles. Existing parts as they are today, new parts as designed. Someone who uses the app should not be able to tell it's a prototype. For a web font, use the nearest system fallback and say so in the header comment.
  - A new UI: the fidelity of a good wireframe. Neutral palette, clear hierarchy, only the decoration the design decided.
- **Diagram**: inline SVG, or HTML boxes with an SVG arrow layer, with a legend and labelled edges. Past about fifteen nodes, you may load Mermaid from a CDN, with a one-line note in the file that it needs network.
- **Reply** with one line on what the visual shows, or what changed, naming question ids. That line becomes the version note.
