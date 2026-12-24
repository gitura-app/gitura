import { useEventListener } from '@vueuse/core'
import { reducedMotion } from '@/components/motion/wow'
import { TYPING, simulateKey, useShortcuts } from './useShortcuts'

export interface VimActions {
  search: () => void
  back: () => void
  tab: (step: 1 | -1) => void
}

const PANE = '[data-vim-pane]'
const ITEM = '[data-vim-item]'
// Where focus lands in a pane entered for the first time, best first.
const ENTRY = ['[aria-current="page"]', '[aria-selected="true"]', '[role="treeitem"][tabindex="0"]', ITEM]
const LINE = 64

const visible = (el: Element): boolean => el.getClientRects().length > 0 && !el.closest('[inert]')
const scrollable = (el: Element): boolean => el.scrollHeight > el.clientHeight && /auto|scroll/.test(getComputedStyle(el).overflowY)

function scrollerOf(el: Element): Element | null {
  // Focus on a pane itself means its content scroller, which sits inside it: the one marked data-vim-scroll, else the first.
  if (el.matches(PANE)) for (const n of [...el.querySelectorAll('[data-vim-scroll]'), ...el.querySelectorAll('*')]) if (scrollable(n)) return n
  for (let n: Element | null = el; n; n = n.parentElement) if (scrollable(n)) return n
  return null
}

/**
 * Vim-style navigation for the whole app, on the `vim*` keys from Settings → Keybindings. Down, up, left, right,
 * first and last are passed to the focused widget as arrow, Home and End keys, so trees, lists, tabs and the thread
 * pager move as they do with those keys. When nothing takes them, focus steps through the pane's `data-vim-item`
 * rows, or else the pane scrolls. Pane keys move between `data-vim-pane` regions in document order.
 */
export function useVimKeys(actions: VimActions): void {
  let pointer: Element | null = null
  const lastFocus = new WeakMap<Element, HTMLElement>()

  useEventListener(document, 'pointerdown', (e: PointerEvent) => (pointer = e.target instanceof Element ? e.target : null), { passive: true })
  useEventListener(document, 'focusin', (e: FocusEvent) => {
    const el = e.target instanceof HTMLElement ? e.target : null
    const pane = el && !el.matches(TYPING) ? el.closest(PANE) : null
    if (el && pane) lastFocus.set(pane, el)
  })
  useEventListener(document, 'focusout', (e: FocusEvent) => {
    if (e.target instanceof HTMLElement) e.target.removeAttribute('data-vim-focus')
  })

  const entry = (pane: Element): HTMLElement | undefined => {
    for (const selector of ENTRY) {
      const found = Array.from(pane.querySelectorAll<HTMLElement>(selector)).find(visible)
      if (found) return found
    }
  }

  function enter(pane: HTMLElement): void {
    const last = lastFocus.get(pane)
    const target = (last?.isConnected && pane.contains(last) && visible(last) ? last : null) ?? entry(pane) ?? pane
    if (target === pane && !pane.hasAttribute('tabindex')) pane.tabIndex = -1
    target.focus()
  }

  function scroll(from: Element, top: number | 'start' | 'end'): void {
    const el = scrollerOf(from)
    if (!el) return
    if (top === 'start' || top === 'end') el.scrollTo({ top: top === 'start' ? 0 : el.scrollHeight, behavior: reducedMotion() ? 'auto' : 'smooth' })
    else el.scrollBy({ top, behavior: Math.abs(top) > LINE && !reducedMotion() ? 'smooth' : 'auto' })
  }

  function half(focus: HTMLElement | null, dir: 1 | -1): void {
    const from = focus ?? (pointer?.isConnected ? pointer : null)
    if (from) scroll(from, dir * 0.5 * (scrollerOf(from)?.clientHeight ?? 0))
  }

  function move(focus: HTMLElement | null, key: 'ArrowDown' | 'ArrowUp' | 'ArrowLeft' | 'ArrowRight' | 'Home' | 'End'): void {
    const vertical = key === 'ArrowDown' || key === 'ArrowUp'
    const edge = key === 'Home' ? 'start' : key === 'End' ? 'end' : null
    if (!focus) {
      if (!vertical && !edge && simulateKey(document.body, key)) return
      // Nothing focused: scroll what was last clicked, or start in the page's first pane with rows.
      if (pointer?.isConnected) return vertical || edge ? scroll(pointer, edge ?? (key === 'ArrowDown' ? LINE : -LINE)) : undefined
      const panes = Array.from(document.querySelectorAll<HTMLElement>(PANE)).filter((p) => visible(p) && p.closest('main'))
      const first = panes.find((p) => entry(p)) ?? panes[0]
      if (first) enter(first)
      return
    }
    // A pane entered before its rows loaded (the file tree) is entered again now that they're here.
    const rows = focus.matches(PANE) ? entry(focus) : undefined
    if (rows) return rows.focus()
    if (simulateKey(focus, key)) return
    const item = focus.closest<HTMLElement>(ITEM)
    if (item && (vertical || edge)) {
      const items = Array.from((item.closest(PANE) ?? document).querySelectorAll<HTMLElement>(ITEM)).filter(visible)
      const i = items.indexOf(item)
      const next = key === 'Home' ? items[0] : key === 'End' ? items[items.length - 1] : items[i + (key === 'ArrowDown' ? 1 : -1)]
      next?.focus()
      return
    }
    if (vertical || edge) scroll(focus, edge ?? (key === 'ArrowDown' ? LINE : -LINE))
  }

  function switchPane(focus: HTMLElement | null, step: 1 | -1): void {
    const scope = focus?.closest('[role="dialog"]') ?? document
    const panes = Array.from(scope.querySelectorAll<HTMLElement>(PANE)).filter(visible)
    const here = focus?.closest<HTMLElement>(PANE)
    const i = here ? panes.indexOf(here) : -1
    const next = i < 0 ? (step > 0 ? panes[0] : panes[panes.length - 1]) : panes[i + step]
    if (next) enter(next)
  }

  const onFocus = (act: (focus: HTMLElement | null) => void) => () => {
    const active = document.activeElement
    run(() => act(active instanceof HTMLElement && active !== document.body ? active : null))
  }
  useShortcuts({
    vimDown: onFocus((f) => move(f, 'ArrowDown')),
    vimUp: onFocus((f) => move(f, 'ArrowUp')),
    vimLeft: onFocus((f) => move(f, 'ArrowLeft')),
    vimRight: onFocus((f) => move(f, 'ArrowRight')),
    vimFirst: onFocus((f) => move(f, 'Home')),
    vimLast: onFocus((f) => move(f, 'End')),
    vimHalfDown: onFocus((f) => half(f, 1)),
    vimHalfUp: onFocus((f) => half(f, -1)),
    vimPrevPane: onFocus((f) => switchPane(f, -1)),
    vimNextPane: onFocus((f) => switchPane(f, 1)),
  }, { overDialogs: true })
  useShortcuts({
    vimNextView: () => actions.tab(1),
    vimPrevView: () => actions.tab(-1),
    vimSearch: actions.search,
    vimBack: actions.back,
    // Leaves the field for its pane, like leaving insert mode; dialogs keep Escape for closing.
    vimLeave: onFocus((field) => {
      const pane = field?.closest<HTMLElement>(PANE)
      field?.blur()
      if (pane) enter(pane)
    }),
  })

  function run(action: () => void): void {
    const before = document.activeElement
    action()
    const now = document.activeElement
    // WebKitGTK shows no :focus-visible after a script moves focus, so mark it for style.css to ring.
    if (now instanceof HTMLElement && now !== before && now !== document.body) now.setAttribute('data-vim-focus', '')
  }
}
