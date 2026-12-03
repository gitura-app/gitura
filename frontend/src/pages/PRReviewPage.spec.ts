import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PRReviewPage from './PRReviewPage.vue'
import DiffReviewView from '@/components/diff/DiffReviewView.vue'
import { useReviewTabs } from '@/composables/useReviewTabs'

vi.mock('@/bindings/gitura/internal/app/app', () => ({
  LoadPR: vi.fn(async () => ({ title: 'Example', state: 'open' })),
  GetCommentThreads: vi.fn(async () => []),
  GetPROverview: vi.fn(async () => ({ reviews: [] })),
  GetPRLocalPath: vi.fn(async () => ''),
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
