import { describe, expect, it, vi } from 'vite-plus/test'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import PRReviewPage from './PRReviewPage.vue'
import DiffReviewView from '@/components/diff/DiffReviewView.vue'
import CommentDetailPanel from '@/components/comment/CommentDetailPanel.vue'
import RunPanel from '@/components/run/RunPanel.vue'
import { useReviewTabs } from '@/composables/useReviewTabs'

const api = vi.hoisted(() => ({ GetPRLocalPath: vi.fn(async (): Promise<string> => '') }))
vi.mock('@/api/pr', () => ({
  LoadPR: vi.fn(async () => ({ title: 'Example', state: 'open' })),
  GetCommentThreads: vi.fn(async () => []),
  GetPROverview: vi.fn(async () => ({ reviews: [] })),
}))
vi.mock('@/bindings/app/internal/app/desktop', () => api)
vi.mock('@/api/preferences', () => ({
  GetToggles: vi.fn(async () => ({})),
  GetKeybindings: vi.fn(async () => ({})),
}))
vi.mock('@/composables/useCommands', async () => {
  const { ref } = await import('vue')
  return { commands: ref([]), loadCommands: vi.fn(async () => {}) }
})
vi.mock('@wailsio/runtime', () => ({ Events: { On: () => () => {} } }))

describe('PRReviewPage visibility', () => {
  it('shows merge controls and enables Files shortcuts by default, but not while explicitly hidden', async () => {
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 1, title: 'Example' } },
      global: {
        stubs: { DiffReviewView: true, RunPanel: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true, teleport: true },
      },
    })
    try {
      await flushPromises()
      useReviewTabs().reviewTab.value = 'files'
      await flushPromises()
      const merge = () => wrapper.find('[aria-label="Merge or close pull request"]')
      const active = () => wrapper.getComponent(DiffReviewView).props('active')
      expect(merge().exists()).toBe(true)
      expect(active()).toBe(true)

      await wrapper.setProps({ shown: false })
      expect(merge().exists()).toBe(false)
      expect(active()).toBe(false)

      await wrapper.setProps({ shown: true })
      expect(merge().exists()).toBe(true)
      expect(active()).toBe(true)
    } finally {
      wrapper.unmount()
    }
  })
})

describe('PRReviewPage runs', () => {
  async function open(path: string) {
    api.GetPRLocalPath.mockResolvedValue(path)
    document.body.innerHTML = '<div id="title-strip-actions"></div><div id="title-strip-pr-actions"></div>'
    const wrapper = mount(PRReviewPage, {
      props: { prItem: { owner: 'org', repo: 'repo', number: 1, title: 'Example' } },
      attachTo: document.body,
      global: { stubs: { DiffReviewView: true, PROverviewPanel: true, CommentSummaryList: true, CommentDetailPanel: true } },
    })
    await flushPromises()
    useReviewTabs().reviewTab.value = 'conversation'
    await flushPromises()
    return wrapper
  }
  const body = () => new DOMWrapper(document.body)
  const runIn = () => body().find('[aria-label="Local checkout for commands"]')

  it('toggles run history from the title strip, with Run in in its bar', async () => {
    const wrapper = await open('/src/repo')
    try {
      const toggle = body().find('#title-strip-actions [aria-label="Run history"]')
      expect(toggle.exists()).toBe(true)
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(false)
      await toggle.trigger('click')
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(runIn().text()).toContain('/src/repo')
    } finally {
      wrapper.unmount()
    }
  })

  it('opens run history and points at Run in when a run starts with no path set', async () => {
    const wrapper = await open('')
    try {
      wrapper.getComponent(CommentDetailPanel).vm.$emit('ran')
      await flushPromises()
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(runIn().text()).toContain('not set')
      expect(document.activeElement).toBe(runIn().element)
    } finally {
      wrapper.unmount()
    }
  })

  it('opens run history without moving focus when the path is set', async () => {
    const wrapper = await open('/src/repo')
    try {
      wrapper.getComponent(CommentDetailPanel).vm.$emit('ran')
      await flushPromises()
      expect(wrapper.getComponent(RunPanel).props('open')).toBe(true)
      expect(document.activeElement).not.toBe(runIn().element)
    } finally {
      wrapper.unmount()
    }
  })
})
