import { afterEach, describe, expect, it } from 'vite-plus/test'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import TitleStrip from './TitleStrip.vue'

enableAutoUnmount(afterEach)

const meta = (number: number) => ({
  owner: 'acme', repo: 'web', number, title: 'Example',
  checks: { state: 'success', total: 1, passed: 1, failed: 0, pending: 0, skipped: 0, failures: [], runs: [{ name: 'build', result: 'passed', state: 'success', url: '' }] },
})

describe('TitleStrip checks', () => {
  it('lists the checks in a dialog, which closes when another pull request opens', async () => {
    const wrapper = mount(TitleStrip, { props: { meta: meta(1), fallback: '' }, global: { stubs: { WindowControls: true } }, attachTo: document.body })
    const dialog = () => document.querySelector('[role="dialog"][data-state="open"]')
    expect(dialog()).toBeNull()
    await wrapper.get('[aria-haspopup="dialog"]').trigger('click')
    expect(dialog()?.textContent).toContain('build')
    await wrapper.setProps({ meta: meta(2) })
    expect(dialog()).toBeNull()
  })
})
