# Frontend guidelines

Vue 3 + TypeScript (strict mode), Vite+ (Vite, Vitest, Oxlint), shadcn-vue and Tailwind CSS v4. Run every script with Bun (`bun run …`). `bun run lint` (Oxlint) and `bun run knip` (dead code) run in `just check`; fix what they find rather than disabling a rule inline.

## Structure

- Components are grouped by feature folder under `src/components/`.
- shadcn-vue components are the single source of UI primitives, with no ad-hoc inline styles.

## Review target

Every call in `api/pr.ts` names the review it acts on, a PR or a local review session, as its first argument. A page showing a review calls `provideReviewTarget` once in its setup and is keyed by that review. Components under it take the getter `useReviewTarget()` returns and read it once when an action starts, so a call in flight keeps its target, or use `useReviewPR()` where only a PR makes sense. Start commands with `runCommands(target, …)` (`composables/useRuns.ts`), never `RunCommands`. Key state shared between pages by its target, and drop an event that names another PR (`samePR`).

## Live pull requests

`useLivePR` keeps the PR on screen in step with GitHub: a changed conversation is merged into the threads shown (known threads and comments keep their objects, so an open edit or reply survives), while a new head, base, title or state only offers Refresh. Never swap a diff or description the user is reading. Proposed replies come from `useProposals(pr)`, one store per PR; a component that shows one works on `proposalEdits`, so a revision never replaces what the user typed.

## Server build

`serverBuild()` (`lib/platform/serverBuild.ts`) is true in a server build's tab, which has no Wails runtime: nothing reachable there may call a Wails binding or `@wailsio/runtime`, at mount or on a click. Hide what only the desktop can do (local reviews and checkouts, commands and the run panel, project folders, window buttons, the launch and `--focus` paths), or use the browser's equivalent: open links with `openExternal(url)` and copy with `copyText(text)` (`lib/platform/openExternal.ts`), import a tour through a file input and `ImportGuide(content)`, save one as a download from `ExportGuide(id, withResults)`. Specs cover the branches (`App.spec.ts`, `SettingsPage.account.spec.ts`, `GuidePage.spec.ts`).

## Layout

Build pages from `components/layout/` so screens stay uniform. Page actions go in the title strip through `TitleActions`, never in a bar of their own. Under it a page or pane gets at most one `PageToolbar` (40px, controls are Button `size="xs"` / `"icon-xs"`). A list pane on the left is a `SidePane`, its rows styled with `lib/listRow.ts`; a page that lists things of one kind is an `IndexPage`, with an `EmptyNote` while empty; a centred error (with Retry), loading, empty or message fill is a `PageState`. A box where the user writes to an agent is a `Composer`, the last child of its scrolling pane's content (no bottom padding on the scroller, or it floats short of the edge). Two- or three-way switches are a `SegmentedSwitch`, small uppercase headings a `SectionHeading`, and key hints a `ShortcutHint`. What a button reveals opens beside it: a `DropdownMenu` to pick one thing, a `Popover` to read or follow links. A `Dialog` is for a decision, a form or a tool that takes over the page; it can't be closed while its action runs, and shows a failure inside. Ask before anything that can't be undone with `components/shell/ConfirmDialog.vue`. A page that loads data passes its reload to `useRefreshKey` (`composables/useRefreshKey.ts`). Never hand-set a Button's height or a Badge's text size: use their size variants.

## Errors

`errorMessage(err)` (`lib/utils.ts`) is the text to show, without the backend's code; branch on the code with `hasErrorCode(err, 'conflict')`, never on the text. A first load that fails is a `PageState` with Retry, not an empty list; a failed refresh keeps what is on screen and toasts.

## Shortcuts

Every rebindable key is an entry in `KEYBINDING_ACTIONS` (`composables/useKeybindings.ts`), and the page that acts on it passes a handler to `useShortcuts` (`composables/useShortcuts.ts`), the app's one listener for them: never add a `keydown` listener that compares a binding. Mark an action that steps through things `motion: true`, so a count repeats it. `composables/useVimKeys.ts`: mark each new page region `data-vim-pane` so Ctrl+H / Ctrl+L can reach it, and mark the focusable rows of a list that has no arrow-key handling of its own `data-vim-item` so `j` / `k` step through them.

## Phones

Below Tailwind `md` (`useMobile()` in `composables/useMobile.ts`), `BottomNav` replaces the rail, and a list pane beside a detail pane shows one at a time. Hide the list with `SidePane`'s `mobile-hidden` and the detail with `max-md:hidden` while nothing is selected, don't auto-select on a phone, and call `usePaneBack(open, 'Back to …', close)` so the title strip's arrow closes the detail (nested views stack, innermost first). In a review view, pass its tab as the last argument, so tapping that view's `BottomNav` button again closes the detail too. Small Button sizes, `PageToolbar`, `SegmentedSwitch` and the title strip grow to touch size below `md` on their own, and the strip puts a PR's title on a row of its own. Use `useMobile()` for behaviour and `max-md:` classes for layout; hover-only controls get `max-md:opacity-100`. Desktop must not change.

## Colour

Success, warning, danger, info and diff colours are the `success`, `warning`, `danger`, `info`, `diff-add|del` (text) and `danger-bg`, `info-bg`, `diff-add-bg|del-bg` (tints, with an opacity) tokens; `destructive` is a button fill, too dark for text in dark mode in `style.css`, never palette classes such as `text-green-600` (`style.spec.ts` flags them; its allow-list holds the few that mean no status).

## Motion

Durations and easing come from the tokens in `src/style.css` (`duration-faster|fast|base|slow|slower`; `ease-out` is the default). Time `animate-in` / `animate-out` with `animation-duration-*`, since a bare `duration-*` turns on `transition: all`. Name the properties in every transition. Shared transition presets and helpers (collapse, crossfade, `Reveal`, `GlideList`, `SwapBox`, `BusyLabel`) live in `src/components/motion/`; reuse them before writing a new one. The `ui-flow` skill covers motion for state changes.

Showpiece effects use the `wow-*` utilities in `style.css` (spring `ease-spring`, `duration-show`) and `motion/wow.ts` (`v-pointer`, `confetti`, `viewTransition`, `reducedMotion()`). Effect colours are only the `wow-1|2|3` tokens (emerald family from the logo). A view transition sets `html[data-vt="<name>"]` while it runs and scopes its `::view-transition-*` rules to it. Settings → Appearance → Effects is off by default; off sets `html[data-effects="off"]`: `reducedMotion()` then returns true, and `style.css` keeps only `animate-in` / `animate-out` and transitions, so gate script effects on `reducedMotion()`. Backdrop blur only goes behind the `glass:` variant (Effects on, and not on WebKitGTK without DMA-BUF).
