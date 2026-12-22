import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type * as model from '@/types/model'
import { proposalEdits, useProposalCounts, useProposals } from './useProposals'

const api = vi.hoisted(() => ({ ListProposals: vi.fn(), PostProposal: vi.fn(), DiscardProposal: vi.fn() }))
vi.mock('@/api/proposals', () => api)
const events = vi.hoisted(() => new Set<(update: object) => void>())
vi.mock('@/lib/platform/events', () => ({
  onEvent: (_name: string, fn: (update: object) => void) => {
    events.add(fn)
    return () => events.delete(fn)
  },
}))

const pr = { owner: 'o', repo: 'r', number: 1 }
const proposal = (id: string, p: object = {}) => ({ ...pr, id, thread_id: Number(id), body: 'b', status: 'open', ...p }) as model.ReplyProposal
const scopes: { stop: () => void }[] = []
function use<T>(fn: () => T): T {
  const scope = effectScope()
  scopes.push(scope)
  const got = scope.run(fn)
  if (got === undefined) throw new Error('no scope')
  return got
}
const update = (u: object) => events.forEach((fn) => fn(u))

beforeEach(() => {
  api.ListProposals.mockReset().mockResolvedValue([proposal('1'), proposal('2', { status: 'posting' }), proposal('3', { status: 'posted' })])
  api.PostProposal.mockReset()
  api.DiscardProposal.mockReset()
})
afterEach(() => scopes.splice(0).forEach((s) => s.stop()))

describe('useProposals', () => {
  it('shares one store per PR, whatever its casing, until the last user goes', async () => {
    const first = use(() => useProposals(pr))
    const second = use(() => useProposals({ ...pr, owner: 'O' }))
    await flushPromises()
    expect(api.ListProposals).toHaveBeenCalledOnce()
    expect(first.proposals).toBe(second.proposals)
    expect(first.proposals.value.map((p) => p.id)).toEqual(['1', '2'])
    scopes.shift()?.stop()
    expect(events.size).toBe(1)
    scopes.shift()?.stop()
    expect(events.size).toBe(0)
  })

  it('reads again on an update about its PR or an unknown one, not on another PR\'s', async () => {
    use(() => useProposals(pr))
    update({ ...pr, number: 2 })
    expect(api.ListProposals).toHaveBeenCalledTimes(1)
    update({ ...pr, repo: 'R' })
    update({ owner: '', repo: '', number: 0 })
    expect(api.ListProposals).toHaveBeenCalledTimes(3)
  })

  it('takes a posted reply off the list, and reads the list again when a post fails', async () => {
    const { proposals, post, isSending } = use(() => useProposals(pr))
    await flushPromises()
    proposalEdits['1'] = { at: '', pr: 'o/r#1', thread_id: 1, body: 'mine' }
    api.PostProposal.mockRejectedValueOnce(new Error('conflict: this reply is already posted'))
    const failing = post('1', 'mine', true)
    expect(isSending('1')).toBe(true)
    await expect(failing).rejects.toThrow('conflict')
    expect(api.ListProposals).toHaveBeenCalledTimes(2)
    expect(proposalEdits['1']).toBeDefined()

    api.PostProposal.mockResolvedValueOnce({ proposal: proposal('1') })
    await post('1', 'mine', true)
    expect(api.PostProposal).toHaveBeenLastCalledWith('1', 'mine', true)
    expect(proposals.value.map((p) => p.id)).toEqual(['2'])
    expect(proposalEdits['1']).toBeUndefined()
    expect(isSending('1')).toBe(false)
  })

  it('takes a post or discard whose answer was lost for done, but not another text', async () => {
    const { post, discard } = use(() => useProposals(pr))
    await flushPromises()
    const lost = new Error('Failed to fetch')
    api.PostProposal.mockRejectedValue(lost)
    api.DiscardProposal.mockRejectedValue(lost)
    proposalEdits['1'] = { at: '', pr: 'o/r#1', thread_id: 1, body: 'mine' }
    const landed = proposal('1', { status: 'posted', body: 'mine', url: 'u' })
    api.ListProposals.mockResolvedValue([landed])
    expect(await post('1', 'mine', true)).toEqual({ proposal: { ...landed, resolve: false } })
    expect(proposalEdits['1']).toBeUndefined()
    await expect(post('1', 'other', true)).rejects.toThrow('Failed to fetch')

    api.ListProposals.mockResolvedValue([proposal('2', { status: 'discarded' })])
    await expect(discard('2')).resolves.toBeUndefined()
    await expect(post('2', 'b', true)).rejects.toThrow('Failed to fetch')
  })

  it('keeps the list and says so when it cannot be read', async () => {
    const { proposals, error, reload } = use(() => useProposals(pr))
    await flushPromises()
    api.ListProposals.mockRejectedValueOnce(new Error('db: gone'))
    await reload()
    expect(error.value).toBe('db: gone')
    expect(proposals.value).toHaveLength(2)
    await reload()
    expect(error.value).toBe('')
  })
})

describe('useProposalCounts', () => {
  it('counts the open proposals of each PR', async () => {
    api.ListProposals.mockResolvedValue([proposal('1'), proposal('2', { owner: 'O' }), proposal('3', { number: 2 })])
    const counts = use(useProposalCounts)
    await flushPromises()
    expect(api.ListProposals).toHaveBeenCalledWith(null, 'open')
    expect([...counts.value]).toEqual([['o/r#1', 2], ['o/r#2', 1]])
  })
})
