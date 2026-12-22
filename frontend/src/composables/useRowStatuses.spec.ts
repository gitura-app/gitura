import { expect, it, describe, vi } from 'vite-plus/test'
import { effectScope, nextTick, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { useRowStatuses } from './useRowStatuses'

const PRStatuses = vi.hoisted(() => vi.fn())
vi.mock('@/api/pr', () => ({ PRStatuses }))
const events = vi.hoisted(() => new Set<(update: object) => void>())
vi.mock('@/lib/platform/events', () => ({
  onEvent: (_name: string, fn: (update: object) => void) => {
    events.add(fn)
    return () => events.delete(fn)
  },
}))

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

  it('drops an answer that an event or a later read overtook', async () => {
    const answers: ((r: object) => void)[] = []
    PRStatuses.mockReset().mockImplementation(() => new Promise((resolve) => answers.push(resolve)))
    const rows = shallowRef([pr(1), pr(2)])
    const scope = effectScope()
    const got = scope.run(() => useRowStatuses(rows))
    const title = (n: number) => got?.statuses.get(`o/r#${n}`)?.title
    events.forEach((fn) => fn({ status: { ...pr(1), title: 'event' } }))
    answers[0]({ prs: [{ ...pr(1), title: 'old' }, { ...pr(2), title: 'first' }] })
    await flushPromises()
    expect([title(1), title(2)]).toEqual(['event', 'first'])

    got?.renew()
    rows.value = [pr(2)]
    await nextTick()
    got?.renew()
    rows.value = [pr(2)]
    await nextTick()
    answers[2]({ prs: [{ ...pr(2), title: 'third' }] })
    answers[1]({ prs: [{ ...pr(2), title: 'second' }] })
    await flushPromises()
    expect(title(2)).toBe('third')
    scope.stop()
  })
})
