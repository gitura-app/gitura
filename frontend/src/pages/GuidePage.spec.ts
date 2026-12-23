import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent, nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import GuidePage from './GuidePage.vue'
import { ResolveGuideLocal } from '@/bindings/app/internal/app/desktop'
import { GetGuide } from '@/api/guide'
import { useReviewTabs } from '@/composables/useReviewTabs'

const build = vi.hoisted(() => ({ server: false }))
vi.mock('@/lib/platform/serverBuild', () => ({ serverBuild: () => build.server }))
vi.mock('@/api/guide', () => ({
  GetGuide: vi.fn(async () => ({
    id: 'g',
    title: 'Tour',
    stops: [
      { id: 'a', title: 'A' },
      { id: 'b', title: 'B' },
    ],
    messages: [],
    published: [],
    last_seq: 1,
  })),
  SetGuideVerdict: vi.fn(async () => {}),
}))
const phone = vi.hoisted(() => ({ on: false }))
vi.mock('@/composables/useMobile', async (importOriginal) => {
  const { ref } = await import('vue')
  return { ...(await importOriginal<object>()), useMobile: () => ref(phone.on) }
})
vi.mock('@/api/preferences', () => ({ GetKeybindings: vi.fn(async () => ({})) }))
vi.mock('@/bindings/app/internal/app/desktop', () => ({ ResolveGuideLocal: vi.fn(async () => ''), SaveGuideFile: vi.fn(), OpenFolderPicker: vi.fn() }))
vi.mock('@wailsio/runtime', () => ({ Events: { On: () => () => {} }, Browser: { OpenURL: vi.fn() } }))

const GuideStopPanel = defineComponent({ props: { stop: Object }, emits: ['decide'], setup: () => () => null })

async function at(step: number) {
  localStorage.setItem('gitura.guideSteps', JSON.stringify({ g: step }))
  const w = mount(GuidePage, {
    props: { guideId: 'g' },
    global: { stubs: { GuideStopPanel, PRReviewPage: true, LocalReviewPage: true, GuideSummary: true, GuideStopTable: true } },
  })
  await flushPromises()
  const decide = async (verdict: string) => {
    const panel = w.getComponent(GuideStopPanel)
    panel.vm.$emit('decide', (panel.props('stop') as model.GuideStop).id, verdict, '', 1)
    await flushPromises()
  }
  return { w, decide, shown: () => (w.findComponent(GuideStopPanel).exists() ? (w.getComponent(GuideStopPanel).props('stop') as model.GuideStop).id : 'summary') }
}

describe('GuidePage', () => {
  beforeEach(() => {
    localStorage.clear()
    phone.on = false
  })

  it('moves to the next stop on approve, and to the summary from the last', async () => {
    const { decide, shown } = await at(0)
    expect(shown()).toBe('a')
    await decide('approve')
    expect(shown()).toBe('b')
    await decide('approve')
    expect(shown()).toBe('summary')
  })

  it('stays on the stop for other verdicts and a cleared verdict', async () => {
    const { decide, shown } = await at(0)
    for (const v of ['comment', 'request_changes', 'skip', '']) {
      await decide(v)
      expect(shown()).toBe('a')
    }
  })

  it('keeps the review actions in the bar on the overview, a stop and the summary', async () => {
    for (const step of [-1, 0, 2]) {
      const { w } = await at(step)
      const actions = w.find('[aria-label="Guided review actions"]')
      expect(actions.exists()).toBe(true)
      expect(actions.element.closest('#guide-diff-toolbar')).toBeNull()
      w.unmount()
    }
  })

  it('opens a local stop only on the desktop', async () => {
    const tour = await GetGuide('g')
    const local = { ...tour, stops: [{ id: 'c', title: 'C', local: { repo: 'acme/api', path: '', base: 'merge-base' } }] } as model.GuideReview
    vi.mocked(GetGuide).mockResolvedValueOnce(local).mockResolvedValueOnce(local)
    build.server = true
    vi.stubGlobal('EventSource', class { addEventListener() {} removeEventListener() {} })
    vi.mocked(ResolveGuideLocal).mockClear()
    const { w } = await at(0)
    expect(ResolveGuideLocal).not.toHaveBeenCalled()
    expect(w.text()).toContain('Open this tour in the desktop app to review local changes.')
    expect(w.text()).not.toContain('Choose folder')
    w.unmount()
    vi.unstubAllGlobals()
    build.server = false

    const desktop = await at(0)
    expect(ResolveGuideLocal).toHaveBeenCalledWith('g', 'c')
    expect(desktop.w.text()).toContain('Choose folder')
  })

  it("shows a stop's notes or its PR one at a time on a phone, the notes first", async () => {
    phone.on = true
    const { reviewTab, uncoverReview } = useReviewTabs()
    const { w, shown } = await at(0)
    expect(shown()).toBe('a')
    reviewTab.value = reviewTab.value === 'files' ? 'overview' : 'files'
    await nextTick()
    expect(w.findComponent(GuideStopPanel).exists()).toBe(false)
    expect(uncoverReview.value).toBeNull()
    await w.get('[aria-label="Stop notes"]').trigger('click')
    expect(shown()).toBe('a')
    uncoverReview.value?.()
    await nextTick()
    expect(w.findComponent(GuideStopPanel).exists()).toBe(false)
    await w.get('[aria-label="Next stop"]').trigger('click')
    await flushPromises()
    expect(shown()).toBe('b')
  })

  it('keeps the notes beside the PR on the desktop when the review view changes', async () => {
    const { reviewTab } = useReviewTabs()
    const { shown } = await at(0)
    reviewTab.value = reviewTab.value === 'files' ? 'overview' : 'files'
    await nextTick()
    expect(shown()).toBe('a')
  })
})

describe('GuidePage leaving a change with unsent comments', () => {
  const discard = vi.fn(async () => {})
  const page = (exposed: object) => defineComponent({ setup: (_, { expose }) => { expose({ draftsSettled: async () => {}, unsentCount: () => 1, ...exposed }); return () => null } })

  async function leave(first: Partial<model.GuideStop>) {
    localStorage.setItem('gitura.guideSteps', JSON.stringify({ g: 0 }))
    const tour = await GetGuide('g')
    vi.mocked(GetGuide).mockResolvedValueOnce({ ...tour, stops: [{ id: 'a', title: 'A', ...first }, { id: 'b', title: 'B', pr: 'o/r#2' }] } as model.GuideReview)
    vi.mocked(ResolveGuideLocal).mockResolvedValueOnce('/repo')
    const PRReviewPage = page({})
    const w = mount(GuidePage, {
      props: { guideId: 'g' },
      global: { stubs: { GuideStopPanel, PRReviewPage, LocalReviewPage: page({ discardPendingReview: discard }), GuideSummary: true, GuideStopTable: true } },
      attachTo: document.body,
    })
    await flushPromises()
    await w.get('[aria-label="Next stop"]').trigger('click')
    await flushPromises()
    const asked = document.body.querySelector('[role="dialog"]')?.textContent ?? ''
    ;[...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find((b) => b.textContent?.includes('Discard'))?.click()
    await flushPromises()
    const shown = (w.getComponent(GuideStopPanel).props('stop') as model.GuideStop).id
    w.unmount()
    return { asked, shown }
  }

  beforeEach(() => discard.mockClear())

  it("leaves a PR's pending review alone and drops only what is not in it yet", async () => {
    const { asked, shown } = await leave({ pr: 'o/r#1' })
    expect(asked).toContain("1 comment isn't in your review yet")
    expect(discard).not.toHaveBeenCalled()
    expect(shown).toBe('b')
  })

  it("discards a local checkout's pending review, which ends with its page", async () => {
    const { asked, shown } = await leave({ local: { repo: 'o/r', path: '', base: 'HEAD' } })
    expect(asked).toContain('1 comment is still pending here')
    expect(discard).toHaveBeenCalledOnce()
    expect(shown).toBe('b')
  })
})
