import { expect, it, describe, vi } from 'vite-plus/test'
import { effectScope, nextTick, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { useRowStatuses } from './useRowStatuses'

const PRStatuses = vi.hoisted(() => vi.fn())
vi.mock('@/api/pr', () => ({ PRStatuses }))
vi.mock('@/lib/platform/events', () => ({ onEvent: () => () => {} }))

const pr = (number: number) => ({ owner: 'O', repo: 'r', number })

describe('useRowStatuses', () => {
  it('asks once for the rows shown, then only for the rows a filter brings in, and for all after renew', async () => {
    PRStatuses.mockImplementation(async (prs: object[]) => ({ prs: prs.map((p, i) => (i ? undefined : { ...p })) }))
    const rows = shallowRef([pr(1), pr(2)])
    const scope = effectScope()
    const got = scope.run(() => useRowStatuses(rows))
    await flushPromises()
    expect(PRStatuses.mock.calls).toEqual([[[pr(1), pr(2)], false]])
    expect([...(got?.statuses.keys() ?? [])]).toEqual(['o/r#1'])

    rows.value = [pr(2), pr(3)]
    await nextTick()
    expect(PRStatuses).toHaveBeenLastCalledWith([pr(3)], false)
    got?.renew()
    rows.value = [pr(3)]
    await nextTick()
    expect(PRStatuses).toHaveBeenLastCalledWith([pr(3)], false)
    expect(PRStatuses).toHaveBeenCalledTimes(3)
    scope.stop()
  })

  it('asks for at most 100 at a time', async () => {
    PRStatuses.mockReset().mockResolvedValue({ prs: [] })
    const scope = effectScope()
    scope.run(() => useRowStatuses(shallowRef(Array.from({ length: 130 }, (_, i) => pr(i + 1)))))
    await flushPromises()
    expect(PRStatuses.mock.calls.map(([prs]) => (prs as object[]).length)).toEqual([100, 30])
    scope.stop()
  })
})
