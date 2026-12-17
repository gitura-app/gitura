import { describe, it, expect } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import CommentDiffHunk from './CommentDiffHunk.vue'

const diffHunk = '@@ -1,3 +1,3 @@\n first\n second\n-const before = 1\n+const after = 1'

describe('CommentDiffHunk', () => {
  it('shows the full hunk by default', () => {
    const wrapper = mount(CommentDiffHunk, { props: { diffHunk } })

    expect(wrapper.findAll('pre > span > span')).toHaveLength(5)
    expect(wrapper.text()).toContain('@@ -1,3 +1,3 @@')
    expect(wrapper.text()).toContain('first')
  })

  it('shows only the last content lines and preserves their original highlight and index', () => {
    const full = mount(CommentDiffHunk, { props: { diffHunk, language: 'typescript', markedLine: 4 } })
    const wrapper = mount(CommentDiffHunk, { props: { diffHunk, language: 'typescript', markedLine: 4, tail: 1 } })
    const rows = wrapper.findAll('pre > span > span')

    expect(rows).toHaveLength(1)
    expect(rows[0].text()).toBe('+const after = 1')
    expect(rows[0].classes()).toContain('border-warning')
    expect(rows[0].html()).toBe(full.findAll('pre > span > span')[4].html())
    expect(rows[0].find('mark').exists()).toBe(true)
  })

  it('shows all available content when the tail exceeds the hunk length', () => {
    const wrapper = mount(CommentDiffHunk, { props: { diffHunk, tail: 10 } })

    expect(wrapper.findAll('pre > span > span')).toHaveLength(4)
    expect(wrapper.text()).not.toContain('@@')
    expect(wrapper.text()).toContain('first')
  })

  it('shows no content for a zero tail', () => {
    const wrapper = mount(CommentDiffHunk, { props: { diffHunk, tail: 0 } })

    expect(wrapper.findAll('pre > span > span')).toHaveLength(0)
  })
})
