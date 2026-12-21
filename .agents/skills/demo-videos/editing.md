# Editing a delivered video

Every edit starts from the video's **work dir** (`press/videos/<work-dir>`): the raw clips, their `*_caps.json`, `cuts.json`, `*.narration.json`, `voice/` and `music.*`. With it, most edits are a re-cut or one short re-take; without it, every edit is a full re-record.

## Pick the cheapest fix

Sort each requested change into the row that owns it, then do the cheapest set of rows that covers all of them. In the reply, name the row for each change, and say why when the answer is a full re-record.

| The change touches | Fix | Cost |
| --- | --- | --- |
| Narration wording or pacing | Edit `<title>.narration.json`, run `voice` and `script`. A line that grows past its beat (`voice` warns it runs into the next) needs that beat re-taken, since the scene held for the old length | Seconds per changed line |
| Timing only: a long hold, a dead wait, the order of parts, a seam | Edit `cuts.json`, then `build`, `script` and `voice` (and `gif` for a feature clip) | One build; `build` re-encodes only parts whose cut or clip changed (a framed video re-renders its whole Remotion pass, about a minute and a half), `voice` reuses every cached line |
| A card (title, chapter or ending card): its text, logo or styling | [Re-shoot the card](#re-shoot-a-card) and swap its span | One short clip and a build |
| One chapter inside the app: an outline, a caption, a click, a UI change in one area | [Re-take the chapter](#re-take-a-chapter) and splice it | A fast replay, one clip and a build |
| The window frame or background of a framed video (`remotion/`) | Edit `remotion/src/Framed.tsx`, then `build`, `voice` | One build |
| The voice itself (`voice-ref.wav`, `VOICE`) | Run `voice`; every line's length changes, so re-take each beat it warns runs into the next, which is usually most of them | Usually a re-record |
| Overlay styling seen on every frame (caption, chip, ring look), or app UI that changed along the whole flow | Re-record every clip | All of it |

An overlay *code* fix whose effect shows in one place (an outline that landed wrong in one chapter) is still a chapter re-take: only the frames where it acted change.

## Re-shoot a card

Cards cover the whole screen, so any app page works as the backdrop.

1. Inject the overlay (SKILL.md step 3.4), clear `__caps`, and record `__run('card', h, p, chips, cta)` or `__run('chapterCard', n, title, sub, icon, ms, kick)`. `save` it as a new clip.
2. In `cuts.json`, end the part before the old card fades in, add the new card's part, and resume the original once its card has faded out to the page. For an opening card, the new card part comes first.

## Re-take a chapter

This needs one scene per chapter (SKILL.md step 4).

1. Run the `press/seed` reset.
2. Set `window.__fast = true` and replay every earlier chapter off camera, in order (`__run(['ch1', 'ch2', 'ch3'])`, then inject again after any full page load and continue). Waits collapse to at most 1 s.
3. Recreate the frame the original shows at the splice: the same page, PR, tab and scroll position, `d.step(…)`, `d.progress(…)`, and any outline or caption still on screen. When the replay itself fails (a step that lands on the view it is already on lets `d.need` match the old view before it re-renders), set that frame up directly with the same calls.
4. Set `window.__fast = false`, clear `__caps`, record only that chapter's scene, and `save` it as a new clip.
5. In `cuts.json`, split the original part around the chapter: end it just before the chapter card fades in, insert the new clip from just before its card to the end of its last beat, and resume the original where the next chapter card begins. Both seams then join near-identical frames.
6. `build`, then `frames <dir> <title>` (both sides of every seam), then `script` and `voice`.

Things created during the replay differ from the original take (a new comment has a later timestamp, a re-seeded PR a new number). Check that the re-taken chapter shows none of them.

A scene that waits on a save with a fixed `d.sleep` can outrun GitHub under `__fast`. When a later step depends on a save (a posted comment, a submitted review), wait for its result with `d.need('…')`.
