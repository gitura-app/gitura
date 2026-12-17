import { describe, it, expect } from 'vite-plus/test'
import { buildSplitLayout } from '@/lib/diff/diffLayout'
import { unifyLayout, type UnifiedItem } from './unifiedLayout'
import type * as model from '@/types/model'

const ctx = (o: number, n: number) => ({ type: 'context', old_no: o, new_no: n, content: `c${o}` })
const del = (o: number) => ({ type: 'delete', old_no: o, new_no: 0, content: `d${o}` })
const add = (n: number) => ({ type: 'add', old_no: 0, new_no: n, content: `a${n}` })
const hunk = (old_start: number, old_lines: number, new_start: number, new_lines: number, lines: object[]) =>
  ({ header: '', old_start, old_lines, new_start, new_lines, lines }) as model.DiffHunkDTO

const shape = (items: UnifiedItem[]) =>
  items.map((i) => (i.type === 'line' ? `${i.side === 'LEFT' ? '-' : '+'}${i.no}${i.alt ? `/${i.alt}` : ''}` : i.type))

describe('unifyLayout', () => {
  it('lists unchanged lines once and each block removed-first, dropping the insertion marks', () => {
    // old: 10 c, 11 d, 12 d, 13 c   new: 10 c, 11 a, 12 c, then pure insert 13 a
    const h = hunk(10, 4, 10, 4, [ctx(10, 10), del(11), del(12), add(11), ctx(13, 12), add(13)])
    const { items, blockStarts } = unifyLayout(buildSplitLayout([h]))
    expect(shape(items)).toEqual(['gap', '+10/10', '-11', '-12', '+11', '+12/13', '+13'])
    expect(blockStarts).toEqual([2, 6])
  })

  it('keeps gaps between hunks and a pure deletion', () => {
    const hunks = [hunk(1, 2, 1, 1, [ctx(1, 1), del(2)]), hunk(9, 1, 8, 2, [ctx(9, 8), add(9)])]
    const { items, blockStarts } = unifyLayout(buildSplitLayout(hunks))
    expect(shape(items)).toEqual(['+1/1', '-2', 'gap', '+8/9', '+9'])
    expect(blockStarts).toEqual([1, 4])
  })
})
