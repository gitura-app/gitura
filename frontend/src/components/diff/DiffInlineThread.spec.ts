import { afterEach, describe, it, expect, vi } from 'vite-plus/test'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import DiffInlineThread from './DiffInlineThread.vue'
import CommentDiffHunk from '@/components/comment/CommentDiffHunk.vue'
import { renderGitHubMarkdown } from '@/lib/markdown/markdown'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'
import { PROPOSAL_POSTED } from '@/composables/useProposals'

const ListProposals = vi.hoisted(() => vi.fn(async (): Promise<object[]> => []))
const PostProposal = vi.hoisted(() => vi.fn())
vi.mock('@/api/proposals', () => ({ ListProposals, PostProposal }))
vi.mock('@/lib/markdown/markdown', async (importOriginal) => {
  const real = await importOriginal<typeof import('@/lib/markdown/markdown')>()
  return { ...real, renderGitHubMarkdown: vi.fn(real.renderGitHubMarkdown) }
})
import type * as model from '@/types/model'

const thread = {
  root_id: 1,
  review_id: 0,
  node_id: 'T1',
  resolved: false,
  outdated: false,
  path: 'a.ts',
  line: 3,
  side: 'RIGHT',
  comments: [{ id: 1, in_reply_to_id: 0, review_id: 0, body: 'hi', author_login: 'dev', author_avatar: '', diff_hunk: '', created_at: '', is_suggestion: false }],
} as model.CommentThreadDTO

enableAutoUnmount(afterEach)

const global = { provide: { [REVIEW_TARGET]: () => ({ owner: 'o', repo: 'r', number: 1 }) } }

describe('DiffInlineThread', () => {
  it.each([
    { resolved: false, outdated: false, expanded: 'true' },
    { resolved: true, outdated: false, expanded: 'false' },
    { resolved: false, outdated: true, expanded: 'false' },
    { resolved: true, outdated: true, expanded: 'false' },
  ])('initializes expansion for resolved=$resolved outdated=$outdated', ({ resolved, outdated, expanded }) => {
    const wrapper = mount(DiffInlineThread, {
      props: { thread: { ...thread, resolved, outdated } as model.CommentThreadDTO, language: 'typescript' },
      global,
    })
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe(expanded)
  })

  it('opens a collapsed thread when a reply draft arrives after it mounted', async () => {
    const drafts = ref<model.DraftCommentDTO[]>([])
    const wrapper = mount(DiffInlineThread, {
      props: { thread: { ...thread, resolved: true } as model.CommentThreadDTO, language: 'typescript' },
      global: { provide: { ...global.provide, replyDrafts: (id: string) => drafts.value.filter((d) => d.thread_id === id) } },
    })
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('false')
    drafts.value = [{ path: 'a.ts', line: 0, side: 'RIGHT', body: 'my reply', thread_id: 'T1' }]
    await nextTick()
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.text()).toContain('my reply')
  })

  it('keeps an unsaved reply edit on its draft when an earlier reply is removed', async () => {
    const reply = (id: number, body: string): model.DraftCommentDTO => ({ id, path: 'a.ts', line: 0, side: 'RIGHT', body, thread_id: 'T1' })
    const drafts = ref([reply(101, 'first'), reply(102, 'second'), reply(103, 'third')])
    const actions = { indexOf: (d: model.DraftCommentDTO) => drafts.value.indexOf(d), update: vi.fn(), remove: vi.fn(), ran: vi.fn() }
    const wrapper = mount(DiffInlineThread, {
      props: { thread, language: 'typescript' },
      global: { provide: { ...global.provide, replyDrafts: (id: string) => drafts.value.filter((d) => d.thread_id === id), draftActions: actions, viewerLogin: ref('dev') } },
    })
    const cards = () => wrapper.findAll('.border-dashed')
    await cards()[1].get('button[aria-label="Edit comment"]').trigger('click')
    await cards()[1].get('textarea').setValue('second, edited')
    drafts.value = drafts.value.slice(1)
    await nextTick()
    expect(cards()[0].get('textarea').element.value).toBe('second, edited')
    expect(cards()[1].find('textarea').exists()).toBe(false)
    expect(cards()[1].text()).toContain('third')
  })

  it('limits the outdated hunk to four content lines when expanded', async () => {
    const outdatedThread = {
      ...thread,
      outdated: true,
      comments: [{ ...thread.comments[0], diff_hunk: '@@ -1,5 +1,5 @@\n first\n second\n third\n fourth\n fifth' }],
    } as model.CommentThreadDTO
    const wrapper = mount(DiffInlineThread, { props: { thread: outdatedThread, language: 'typescript' }, global })
    await wrapper.get('button[aria-expanded]').trigger('click')

    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    const hunk = wrapper.getComponent(CommentDiffHunk)
    expect(hunk.props('tail')).toBe(4)
    expect(hunk.text()).not.toContain('first')
    expect(hunk.text()).toContain('second')
    expect(hunk.text()).toContain('fifth')
  })

  it('keeps an unsent reply across collapse and expand', async () => {
    const wrapper = mount(DiffInlineThread, { props: { thread, language: 'typescript' }, global })
    await wrapper.find('textarea').setValue('draft reply')

    const header = wrapper.find('button[aria-expanded]')
    await header.trigger('click')
    expect(header.attributes('aria-expanded')).toBe('false')
    await header.trigger('click')

    expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('draft reply')
  })

  it('does not re-render comment markdown when the thread is collapsed', async () => {
    const wrapper = mount(DiffInlineThread, { props: { thread, language: 'typescript' }, global })
    vi.mocked(renderGitHubMarkdown).mockClear()

    await wrapper.find('button[aria-expanded]').trigger('click')

    expect(renderGitHubMarkdown).not.toHaveBeenCalled()
  })
})

describe('DiffInlineThread proposed reply', () => {
  it('opens a resolved thread that has one, with the card over the reply box', async () => {
    ListProposals.mockResolvedValue([{ id: 'p', owner: 'o', repo: 'r', number: 1, thread_id: 1, source: 'Claude Code', body: 'proposed text', resolve: false, status: 'open', created_at: '', updated_at: '' }])
    mount(DiffInlineThread, { props: { thread, language: 'typescript' }, global })
    await flushPromises()
    const wrapper = mount(DiffInlineThread, { props: { thread: { ...thread, resolved: true }, language: 'typescript' }, global })
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[aria-label="Reply proposed by Claude Code"]').text()).toContain('proposed text')
  })

  it.each([
    { warning: undefined, expanded: 'false' },
    { warning: 'not resolved', expanded: 'true' },
  ])('collapses once its reply is posted and the thread resolved (warning: $warning)', async ({ warning, expanded }) => {
    const proposal = { id: 'p', owner: 'o', repo: 'r', number: 1, thread_id: 1, source: 'Claude Code', body: 'proposed text', resolve: true, status: 'open', created_at: '', updated_at: '' }
    ListProposals.mockResolvedValue([proposal])
    PostProposal.mockResolvedValue({ proposal: { ...proposal, status: 'posted' }, warning })
    const posted = vi.fn()
    const wrapper = mount(DiffInlineThread, { props: { thread, language: 'typescript' }, global: { provide: { ...global.provide, [PROPOSAL_POSTED]: posted } } })
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text() === 'Post reply')?.trigger('click')
    await flushPromises()
    expect(wrapper.find('[aria-label^="Reply proposed"]').exists()).toBe(false)
    expect(posted).toHaveBeenCalledOnce()
    expect(wrapper.get('button[aria-expanded]').attributes('aria-expanded')).toBe(expanded)
  })
})
