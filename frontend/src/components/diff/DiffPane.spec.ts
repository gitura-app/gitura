import { describe, expect, it } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import type { PaneItem } from '@/lib/diff/diffLayout'
import DiffPane from './DiffPane.vue'

const items: PaneItem[] = [1, 2, 3, 4].map((no) => ({ type: 'line', key: `r${no}`, no, content: `line ${no}`, hunk: 0, block: -1 }))

describe('DiffPane', () => {
  it('marks the focused lines on its own side only', () => {
    const props = { items, blockKinds: [], split: true, language: '', inlineKeys: new Set<string>(), wrap: true }
    const right = mount(DiffPane, { props: { ...props, side: 'RIGHT', focus: { side: 'RIGHT', from: 2, to: 3 } } })
    expect(right.findAll('[data-focus-line]').map((r) => r.attributes('data-focus-line'))).toEqual(['2', '3'])

    const left = mount(DiffPane, { props: { ...props, side: 'LEFT', focus: { side: 'RIGHT', from: 2, to: 3 } } })
    expect(left.findAll('[data-focus-line]')).toHaveLength(0)
  })
})
