import { computed, nextTick, ref, watch } from 'vue'
import type { Ref } from 'vue'
import { canMorph, morph } from '@/components/shell/morph'
import { prKey } from '@/lib/pr/prKey'
import type { PRRef } from '@/types/pr'

/** The pages the signed-in shell routes between. */
export type AppPage = 'prList' | 'review' | 'local' | 'guides' | 'guide' | 'grills' | 'grill' | 'inbox'
/** What the shell shows: the boot screen until the saved sign-in is checked, then sign-in or a page. */
export type ShellPage = AppPage | 'boot' | 'auth'

const PAGE_DEPTH: Record<ShellPage, number> = { boot: 0, auth: 0, prList: 1, inbox: 1, guides: 1, grills: 1, review: 2, local: 2, guide: 2, grill: 2 }
// arrive and signOut are rare; the others are page changes, moved one tier faster because they repeat all day.
// hidden! takes the old page away in one frame where fading it out over the new one dropped frames.
const PAGE_MOTION = {
  arrive: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2 animation-duration-slower', leave: 'animate-out fade-out-0 animation-duration-slow' },
  signOut: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2 animation-duration-slower', leave: 'hidden!' },
  deeper: { enter: 'animate-in fade-in-0 slide-in-from-bottom-2', leave: 'animate-out fade-out-0 slide-out-to-top-2 animation-duration-fast' },
  back: { enter: 'animate-in fade-in-0 slide-in-from-top-2', leave: 'hidden!' },
  sibling: { enter: 'animate-in fade-in-0', leave: 'hidden!' },
}

/**
 * How the shell moves between pages: the enter and leave classes for a change of `page`, the scroll positions kept-alive
 * pages get back, and `morphPage`, which makes a change as the view transition `page`.
 */
export function usePageMotion(page: Readonly<Ref<ShellPage>>) {
  // A kept-alive page is detached while it is away, which resets its scroll position; put it back before the enter starts.
  const pageScroll = new WeakMap<Element, number>()
  const motion = ref<keyof typeof PAGE_MOTION>('arrive')
  // sync: the classes must be chosen before the render that swaps the page.
  watch(
    page,
    (now, was) => {
      const step = PAGE_DEPTH[now] - PAGE_DEPTH[was]
      motion.value = !PAGE_DEPTH[was] ? 'arrive' : !PAGE_DEPTH[now] ? 'signOut' : step > 0 ? 'deeper' : step < 0 ? 'back' : 'sibling'
    },
    { flush: 'sync' },
  )
  const pageMotion = computed(() => PAGE_MOTION[motion.value])

  // The PR list row title that is the other end of the title strip title's flight (see the `page` rules in shell/viewTransitions.css).
  let flown: Element | null = null
  function fly(pr: PRRef | null) {
    flown?.removeAttribute('data-vt-title')
    flown = pr && document.querySelector(`[data-pr-key="${CSS.escape(prKey(pr))}"] [data-pr-title]`)
    flown?.setAttribute('data-vt-title', '')
  }

  let turns = 0
  /** Makes `change` as the view transition `page`; `pr` is the pull request whose title flies between its row and the title strip. */
  async function morphPage(back: boolean, pr: PRRef | null, change: () => void) {
    if (!canMorph()) return change()
    const turn = ++turns
    document.documentElement.toggleAttribute('data-vt-back', back)
    if (!back) fly(pr)
    await morph('page', async () => {
      change()
      if (!back) return
      await nextTick()
      fly(pr)
    })
    if (turn !== turns) return
    fly(null)
    document.documentElement.removeAttribute('data-vt-back')
  }

  return { pageMotion, pageScroll, morphPage }
}
