import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { ignorePR, loadIgnoredPRs, unignorePR, useIgnoredPRs } from './useIgnoredPRs'

const api = vi.hoisted(() => ({
  get: vi.fn<() => Promise<string[]>>(),
  ignore: vi.fn<(entry: string) => Promise<string[]>>(),
  unignore: vi.fn<(entry: string) => Promise<string[]>>(),
}))
vi.mock('@/api/preferences', () => ({ GetIgnoredPRs: api.get, IgnorePR: api.ignore, UnignorePR: api.unignore }))
vi.mock('vue-sonner', () => ({ toast: { error: vi.fn() } }))

function deferred<T>() {
  let resolve: (v: T) => void = () => {}
  const promise = new Promise<T>((r) => (resolve = r))
  return { promise, resolve }
}

describe('useIgnoredPRs', () => {
  it('keeps an edit over a read that answers while it is pending, and shows the saved list after a failure', async () => {
    const { ignoredPRs } = useIgnoredPRs()
    const read = deferred<string[]>()
    api.get.mockReturnValueOnce(read.promise)
    api.ignore.mockResolvedValueOnce(['old/repo', 'new/repo'])

    const loading = loadIgnoredPRs()
    const editing = ignorePR('new/repo')
    read.resolve([])
    await loading
    expect(ignoredPRs.value).toEqual(['new/repo'])
    await editing
    expect(ignoredPRs.value).toEqual(['old/repo', 'new/repo'])

    api.ignore.mockRejectedValueOnce(new Error('settings: save'))
    api.get.mockResolvedValueOnce(['old/repo', 'new/repo'])
    await ignorePR('other/repo')
    await flushPromises()
    expect(ignoredPRs.value).toEqual(['old/repo', 'new/repo'])
  })

  it('sends Undo only after its ignore has answered', async () => {
    const { ignoredPRs } = useIgnoredPRs()
    const added = deferred<string[]>()
    api.ignore.mockReturnValueOnce(added.promise)
    api.unignore.mockResolvedValueOnce(['old/repo', 'new/repo'])

    const ignoring = ignorePR('x/y')
    const undoing = unignorePR('x/y')
    await flushPromises()
    expect(api.unignore).not.toHaveBeenCalled()

    added.resolve(['old/repo', 'new/repo', 'x/y'])
    await Promise.all([ignoring, undoing])
    expect(api.unignore).toHaveBeenCalledWith('x/y')
    expect(ignoredPRs.value).toEqual(['old/repo', 'new/repo'])
  })
})
