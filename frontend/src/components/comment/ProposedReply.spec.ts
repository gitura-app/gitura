import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import { PROPOSAL_POSTED, proposalEdits } from '@/composables/useProposals'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const api = vi.hoisted(() => ({ ListProposals: vi.fn(), PostProposal: vi.fn(), DiscardProposal: vi.fn() }))
vi.mock('@/api/proposals', () => api)
vi.mock('@/lib/platform/events', () => ({ onEvent: () => () => {} }))
const toast = vi.hoisted(() => Object.assign(vi.fn(), { error: vi.fn() }))
vi.mock('vue-sonner', () => ({ toast }))

import ProposedReply from './ProposedReply.vue'
import ReplyComposer from './ReplyComposer.vue'

enableAutoUnmount(afterEach)

const proposal: model.ReplyProposal = {
  id: 'p1', source: 'Claude Code', owner: 'o', repo: 'r', number: 1, thread_id: 5, body: 'Fixed in **abc**', note: 'See abc', resolve: true,
  status: 'open', created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
}
const thread: model.CommentThreadDTO = { root_id: 5, review_id: 1, node_id: 'T', comments: [], resolved: false, path: 'a.ts', line: 1, side: 'RIGHT', outdated: false }
const posted = vi.fn()
const global = { provide: { [REVIEW_TARGET]: () => ({ owner: 'o', repo: 'r', number: 1 }), [PROPOSAL_POSTED]: posted } }
const open = (p: Partial<model.ReplyProposal> = {}, on: model.CommentThreadDTO | undefined = thread) =>
  mount(ProposedReply, { props: { proposal: { ...proposal, ...p }, thread: on }, global, attachTo: document.body })
const button = (w: ReturnType<typeof open>, label: string) => w.findAll('button').find((b) => b.text() === label)
async function write(w: ReturnType<typeof open>, text: string) {
  await button(w, 'Edit')?.trigger('click')
  await w.get('textarea').setValue(text)
}

beforeEach(() => {
  api.ListProposals.mockReset().mockResolvedValue([proposal])
  api.PostProposal.mockReset().mockResolvedValue({ proposal })
  api.DiscardProposal.mockReset().mockResolvedValue(undefined)
  toast.mockClear()
  toast.error.mockClear()
  posted.mockClear()
  for (const id of Object.keys(proposalEdits)) delete proposalEdits[id]
})

describe('ProposedReply', () => {
  it('shows who proposes what and why, and posts the text as edited with the choice to resolve', async () => {
    const w = open()
    expect(w.text()).toContain('Claude Code')
    expect(w.text()).toContain('See abc')
    expect(w.get('strong').text()).toBe('abc')
    expect(w.get('[role="checkbox"]').attributes('aria-checked')).toBe('true')

    await write(w, 'My words')
    expect(document.activeElement).toBe(w.get('textarea').element)
    await w.get('[role="checkbox"]').trigger('click')
    await w.get('textarea').trigger('keydown', { key: 'Enter', ctrlKey: true })
    await flushPromises()
    expect(api.PostProposal).toHaveBeenCalledWith('p1', 'My words', false)
    expect(posted).toHaveBeenCalledWith({ proposal })
  })

  it('keeps the edits when the agent revises the reply, until the user takes the new text', async () => {
    const w = open()
    await write(w, 'My words')
    await w.setProps({ proposal: { ...proposal, body: 'Second draft', created_at: '2026-01-01T01:00:00Z' } })
    expect(w.get('textarea').element.value).toBe('My words')
    expect(w.get('[role="status"]').text()).toContain('Your edits are kept.')

    await button(w, 'Use the new text')?.trigger('click')
    expect(w.get('textarea').element.value).toBe('Second draft')
    expect(w.find('[role="status"]').exists()).toBe(false)
  })

  it('says that an unedited reply was revised, as its text changes', async () => {
    const w = open()
    await w.setProps({ proposal: { ...proposal, body: 'Second draft', created_at: '2026-01-01T01:00:00Z' } })
    expect(w.text()).toContain('Second draft')
    expect(w.get('[role="status"]').text()).toBe('The agent revised this reply.')
  })

  it('keeps the text and shows the error after a failed post, whose text is no revision', async () => {
    const w = open()
    await write(w, 'My words')
    api.PostProposal.mockRejectedValueOnce(new Error('github: 502'))
    await button(w, 'Post reply')?.trigger('click')
    await flushPromises()
    await w.setProps({ proposal: { ...proposal, body: 'My words', error: 'github: 502', created_at: '2026-01-01T01:00:00Z' } })
    expect(w.get('[role="alert"]').text()).toBe('github: 502')
    expect(w.get('textarea').element.value).toBe('My words')
    expect(w.find('[role="status"]').exists()).toBe(false)
    expect(posted).not.toHaveBeenCalled()
  })

  it('moves an edited text to the reply box when the proposal was handled elsewhere', async () => {
    const w = open()
    await write(w, 'My words')
    api.PostProposal.mockRejectedValueOnce(new Error('conflict: this reply is already posted'))
    api.ListProposals.mockResolvedValue([])
    await button(w, 'Post reply')?.trigger('click')
    await flushPromises()
    expect(toast.error).toHaveBeenCalledWith('This reply was already posted or discarded somewhere else.')
    expect(mount(ReplyComposer, { props: { threadRootId: 5 }, global }).get('textarea').element.value).toBe('My words')
  })

  it('waits for a post under way elsewhere, and offers Post again once that one died', async () => {
    const fresh = open({ status: 'posting', updated_at: new Date().toISOString() })
    expect(fresh.findAll('button').every((b) => b.attributes('disabled') !== undefined)).toBe(true)

    const dead = open({ status: 'posting', updated_at: new Date(Date.now() - 4 * 60_000).toISOString() })
    expect(dead.get('[role="alert"]').text()).toContain('Post it again')
    await button(dead, 'Post again')?.trigger('click')
    await flushPromises()
    expect(api.PostProposal).toHaveBeenCalledOnce()
  })

  it('asks before discarding edits, and discards an untouched reply at once', async () => {
    const w = open()
    await write(w, 'My words')
    await button(w, 'Discard')?.trigger('click')
    await flushPromises()
    expect(api.DiscardProposal).not.toHaveBeenCalled()
    const confirm = [...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find((b) => b.textContent?.trim() === 'Discard reply')
    confirm?.click()
    await flushPromises()
    expect(api.DiscardProposal).toHaveBeenCalledWith('p1')

    await button(open({ id: 'p2' }), 'Discard')?.trigger('click')
    expect(api.DiscardProposal).toHaveBeenLastCalledWith('p2')
  })

  it('offers only Discard without a thread, and no resolve on a resolved one', () => {
    const gone = mount(ProposedReply, { props: { proposal }, global })
    expect(gone.findAll('button').map((b) => b.text())).toEqual(['Discard'])
    expect(open({}, { ...thread, resolved: true }).find('[role="checkbox"]').exists()).toBe(false)
  })

  it('takes text typed back to the draft for no edit when the agent revises it', async () => {
    const w = open()
    await write(w, 'My words')
    await w.get('textarea').setValue(proposal.body)
    await w.setProps({ proposal: { ...proposal, body: 'Second draft', created_at: '2026-01-01T01:00:00Z' } })
    expect(w.get('textarea').element.value).toBe('Second draft')
    expect(w.get('[role="status"]').text()).toBe('The agent revised this reply.')
  })

  it('shows a post whose answer was lost as posted, without copying its text to the reply box', async () => {
    const w = open()
    await write(w, 'My words')
    api.PostProposal.mockRejectedValueOnce(new Error('Failed to fetch'))
    const landed = { ...proposal, status: 'posted', body: 'My words' }
    api.ListProposals.mockResolvedValue([landed])
    await button(w, 'Post reply')?.trigger('click')
    await flushPromises()
    // Nobody said whether the thread was resolved, so the page must not show it so.
    expect(posted).toHaveBeenCalledWith({ proposal: { ...landed, resolve: false } })
    expect(toast.error).not.toHaveBeenCalled()
    expect(toast).not.toHaveBeenCalled()
  })
})
