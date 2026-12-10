import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import GuidePage from './GuidePage.vue'
import { ResolveGuideLocal } from '@/bindings/app/internal/app/app'
import { GetGuide } from '@/api/guide'

const build = vi.hoisted(() => ({ server: false }))
vi.mock('@/lib/serverBuild', () => ({ serverBuild: () => build.server }))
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
vi.mock('@/api/preferences', () => ({ GetKeybindings: vi.fn(async () => ({})) }))
vi.mock('@/bindings/app/internal/app/app', () => ({ ResolveGuideLocal: vi.fn(async () => ''), SaveGuideFile: vi.fn(), OpenFolderPicker: vi.fn() }))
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
  beforeEach(() => localStorage.clear())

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
})
