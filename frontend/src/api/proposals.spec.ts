import { expect, it, describe, vi } from 'vite-plus/test'
import { CallError } from '@/lib/platform/http'
import { DiscardProposal, ListProposals, PostProposal } from './proposals'

const call = vi.hoisted(() => vi.fn(async (..._args: unknown[]) => undefined))
vi.mock('@/lib/platform/http', async (importOriginal) => ({ ...(await importOriginal<object>()), call }))

describe('proposal routes', () => {
  it('names the PR to list, and the proposal to post or discard', async () => {
    await ListProposals({ owner: 'acme', repo: 'web', number: 7 }, '')
    await ListProposals(null, 'open')
    await PostProposal('a/b', 'text', true)
    await DiscardProposal('a/b')
    expect(call.mock.calls).toEqual([
      ['GET', '/proposals?status=&owner=acme&repo=web&number=7'],
      ['GET', '/proposals?status=open'],
      ['POST', '/proposals/a%2Fb/post', { body: 'text', resolve: true }],
      ['DELETE', '/proposals/a%2Fb'],
    ])
  })

  it('lists none on a server that has no proposals, and passes any other failure on', async () => {
    call.mockRejectedValueOnce(new CallError('404 Not Found', 404)).mockRejectedValueOnce(new CallError('github: down', 424))
    expect(await ListProposals(null, 'open')).toEqual([])
    await expect(ListProposals(null, 'open')).rejects.toThrow('github: down')
  })
})
