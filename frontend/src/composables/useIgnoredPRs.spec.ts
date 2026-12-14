import { describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { ignorePR, loadIgnoredPRs, useIgnoredPRs } from './useIgnoredPRs'

const api = vi.hoisted(() => ({
  get: vi.fn<() => Promise<string[]>>(),
  ignore: vi.fn<(entry: string) => Promise<string[]>>(),
}))
vi.mock('@/api/preferences', () => ({ GetIgnoredPRs: api.get, IgnorePR: api.ignore, UnignorePR: vi.fn() }))
vi.mock('vue-sonner', () => ({ toast: { error: vi.fn() } }))

describe('useIgnoredPRs', () => {
  it('keeps an edit over a read that started before it, and shows the saved list after a failure', async () => {
    const { ignoredPRs } = useIgnoredPRs()
    let answerRead: (list: string[]) => void = () => {}
    api.get.mockReturnValueOnce(new Promise((resolve) => (answerRead = resolve)))
    api.ignore.mockResolvedValueOnce(['old/repo', 'new/repo'])

    const read = loadIgnoredPRs()
    await ignorePR('new/repo')
    answerRead([])
    await read
    expect(ignoredPRs.value).toEqual(['old/repo', 'new/repo'])

    api.ignore.mockRejectedValueOnce(new Error('settings: save'))
    api.get.mockResolvedValueOnce(['old/repo', 'new/repo'])
    await ignorePR('other/repo')
    await flushPromises()
    expect(ignoredPRs.value).toEqual(['old/repo', 'new/repo'])
  })
})
