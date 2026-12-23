import { describe, it, expect, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'
import { useReviewTabs, type ReviewTab } from '@/composables/useReviewTabs'

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useMediaQuery: () => ref(true),
}))

const { usePaneBack } = await import('@/composables/useMobile')
const { default: BottomNav } = await import('./BottomNav.vue')

const { reviewTab, uncoverReview } = useReviewTabs()
const meta = { owner: 'acme', repo: 'web', number: 1, title: 'Fix it' }

function mountNav(tab?: ReviewTab) {
  const open = ref(true)
  const wrapper = mount(defineComponent({
    setup() {
      usePaneBack(() => open.value, 'Back', () => (open.value = false), tab)
      return () => h(BottomNav, { meta, login: 'me' })
    },
  }), { global: { stubs: { UserMenu: true } } })
  return { open, wrapper, tap: (name: string) => wrapper.get(`[aria-label^="${name}"]`).trigger('click') }
}

describe('BottomNav review views', () => {
  it.each([['files', 'Files'], ['conversation', 'Conversation']] as const)('tapping %s while it is on screen returns to its list', async (tab, name) => {
    reviewTab.value = tab
    const { open, wrapper, tap } = mountNav(tab)
    await tap(name)
    expect(open.value).toBe(false)
    expect(reviewTab.value).toBe(tab)
    wrapper.unmount()
  })

  it('keeps the open file when coming from another view', async () => {
    reviewTab.value = 'overview'
    const { open, wrapper, tap } = mountNav('files')
    await tap('Files')
    await nextTick()
    expect(reviewTab.value).toBe('files')
    expect(open.value).toBe(true)
    wrapper.unmount()
  })

  it("shows the review first while a stop's notes cover it", async () => {
    reviewTab.value = 'files'
    const { open, wrapper, tap } = mountNav('files')
    const uncover = vi.fn(() => { uncoverReview.value = null })
    uncoverReview.value = uncover
    await tap('Files')
    expect(uncover).toHaveBeenCalledOnce()
    expect(open.value).toBe(true)
    await tap('Files')
    expect(open.value).toBe(false)
    wrapper.unmount()
  })

  it('leaves a guided stop open', async () => {
    reviewTab.value = 'files'
    const { open, wrapper, tap } = mountNav()
    await tap('Files')
    expect(open.value).toBe(true)
    wrapper.unmount()
  })
})
