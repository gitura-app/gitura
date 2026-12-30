import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import TitleStrip from './TitleStrip.vue'

const getPRStack = vi.hoisted(() => vi.fn())
vi.mock('@/api/pr', () => ({ GetPRStack: getPRStack }))

enableAutoUnmount(afterEach)

const meta = (number: number) => ({
  owner: 'acme', repo: 'web', number, title: 'Example',
  checks: { state: 'success', total: 1, passed: 1, failed: 0, pending: 0, skipped: 0, failures: [], runs: [{ name: 'build', result: 'passed', state: 'success', url: '' }] },
})

describe('TitleStrip checks', () => {
  it('lists the checks beside their icon, as a pane of its own, and closes when another pull request opens', async () => {
    const wrapper = mount(TitleStrip, { props: { meta: meta(1), fallback: '' }, global: { stubs: { WindowControls: true } }, attachTo: document.body })
    const dialog = () => document.querySelector('[role="dialog"][data-state="open"]')
    expect(dialog()).toBeNull()
    await wrapper.get('[aria-haspopup="dialog"]').trigger('click')
    expect(dialog()?.textContent).toContain('build')
    expect(dialog()?.hasAttribute('data-vim-pane')).toBe(true)
    await wrapper.setProps({ meta: meta(2) })
    expect(dialog()).toBeNull()
  })
})

describe('TitleStrip stack', () => {
  it('says where in its stack the pull request is, and nothing outside one', async () => {
    const wrapper = mount(TitleStrip, { props: { meta: { ...meta(1), stack: { position: 2, size: 4, base: 'main' } }, fallback: '' }, global: { stubs: { WindowControls: true } } })
    expect(wrapper.text()).toContain('Stack 2 of 4')
    await wrapper.setProps({ meta: meta(1) })
    expect(wrapper.text()).not.toContain('Stack')
  })

  it('lists the whole stack from its badge, and opens the one picked', async () => {
    getPRStack.mockResolvedValue([
      { number: 3, title: 'Base', state: 'merged', is_draft: false, html_url: 'u3' },
      { number: 1, title: 'Example', state: 'open', is_draft: false, html_url: 'u1' },
      { number: 4, title: 'Above', state: 'open', is_draft: true, html_url: 'u4' },
    ])
    const wrapper = mount(TitleStrip, { props: { meta: { ...meta(1), stack: { position: 2, size: 3, base: 'main' } }, fallback: '' }, global: { stubs: { WindowControls: true } }, attachTo: document.body })
    await wrapper.get('[aria-haspopup="menu"]').trigger('keydown', { key: 'Enter' })
    await flushPromises()
    const rows = [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')]
    expect(rows.map((r) => r.textContent?.trim())).toEqual(['#3BaseMerged', '#1ExampleThis one', '#4AboveDraft'])
    expect(rows.map((r) => r.getAttribute('aria-disabled'))).toEqual([null, 'true', null])
    rows[2].click()
    await flushPromises()
    expect(wrapper.emitted('open-review')).toEqual([[{ owner: 'acme', repo: 'web', number: 4, title: 'Above', state: 'open', is_draft: true, html_url: 'u4' }]])
  })
})
