import { describe, it, expect, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { reactive, ref } from 'vue'
import type { UnsentComments } from '@/lib/diff/diffLayout'
import type * as model from '@/types/model'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useMediaQuery: () => ref(true),
}))
const api = vi.hoisted(() => ({
  SyncPendingReview: vi.fn(async () => ({ review_id: 0, comments: [], has_pending: false, head_sha: '' })),
  GetPRFiles: vi.fn(async () => [{ filename: 'a.ts', status: 'modified', additions: 1, deletions: 1, changes: 2, is_binary: false }]),
  GetViewedFiles: vi.fn(async () => ({ files: [] })),
  GetFileDiff: vi.fn(async () => ({ hunks: [] })),
}))
vi.mock('@/api/pr', () => api)
vi.mock('@/api/preferences', () => ({ GetToggles: async () => ({}), GetKeybindings: async () => ({}) }))

const { default: DiffReviewView } = await import('./DiffReviewView.vue')
const { default: DiffFileSidebar } = await import('./DiffFileSidebar.vue')
const { default: DiffFileView } = await import('./DiffFileView.vue')
const { paneBack } = await import('@/composables/useMobile')

describe('DiffReviewView on a phone', () => {
  it('starts on the file list, opens a tapped file full width, and the back arrow returns to the list', async () => {
    const wrapper = mount(DiffReviewView, {
      props: { threads: [], showThreads: true, isOwnPr: false, headSha: '', active: true, unsentComments: reactive(new Map()) as UnsentComments },
      global: { provide: { [REVIEW_TARGET]: () => ({ owner: 'o', repo: 'r', number: 1 }) }, stubs: { DiffFileSidebar: true, DiffFileView: true } },
    })
    await flushPromises()
    const sidebar = wrapper.findComponent(DiffFileSidebar)
    const listBox = () => sidebar.element.parentElement?.className ?? ''
    const diffBox = () => [...(sidebar.element.parentElement?.parentElement?.lastElementChild?.classList ?? [])]
    expect(listBox()).not.toContain('max-md:hidden')
    expect(diffBox()).toContain('max-md:hidden')
    expect(sidebar.props('selectedKey')).toBeNull()
    expect(paneBack.value).toBeNull()

    sidebar.vm.$emit('select', 'a.ts')
    await flushPromises()
    expect(listBox()).toContain('max-md:hidden')
    expect(diffBox()).not.toContain('max-md:hidden')
    expect(paneBack.value?.label).toBe('Back to files')

    paneBack.value?.go()
    await flushPromises()
    expect(diffBox()).toContain('max-md:hidden')
    expect(paneBack.value).toBeNull()
    wrapper.unmount()
  })
})

describe('DiffFileView on a phone', () => {
  it('lists both sides of a modified file in one pane', () => {
    const file = { filename: 'a.ts', status: 'modified', additions: 1, deletions: 1, changes: 2, is_binary: false } as model.PRFileDTO
    const diff = {
      filename: 'a.ts', status: 'modified', is_binary: false, total_additions: 1, total_deletions: 1,
      hunks: [{ header: '@@', old_start: 1, old_lines: 2, new_start: 1, new_lines: 2, lines: [
        { type: 'context', old_no: 1, new_no: 1, content: 'same' },
        { type: 'delete', old_no: 2, new_no: 0, content: 'old' },
        { type: 'add', old_no: 0, new_no: 2, content: 'new' },
      ] }],
    } as model.ParsedDiffDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [], drafts: [], showThreads: true, wrapLines: true, commentable: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
    })
    expect(wrapper.findAll('[data-vim-scroll]')).toHaveLength(1)
    expect(wrapper.text()).not.toContain('Base')
    expect(wrapper.findAll('button[aria-label^="Comment on"]').map((b) => b.attributes('aria-label'))).toEqual([
      'Comment on new line 1',
      'Comment on old line 2 (deleted)',
      'Comment on new line 2 (added)',
    ])
    wrapper.unmount()
  })
})
