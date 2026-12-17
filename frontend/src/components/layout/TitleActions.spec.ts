import { describe, expect, it } from 'vite-plus/test'
import { defineComponent, h, KeepAlive, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import TitleActions from './TitleActions.vue'

describe('TitleActions', () => {
  it('takes its actions out of the strip while its page is kept alive in the background', async () => {
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    const Page = defineComponent({ name: 'Page', render: () => h(TitleActions, null, () => h('button', 'Refresh')) })
    const Other = defineComponent({ name: 'Other', render: () => h('p', 'other') })
    const shown = ref<'page' | 'other'>('page')
    const w = mount(() => h(KeepAlive, null, [shown.value === 'page' ? h(Page) : h(Other)]), { attachTo: document.body })
    await nextTick()
    const strip = () => document.getElementById('title-strip-actions')?.textContent
    expect(strip()).toBe('Refresh')
    shown.value = 'other'
    await nextTick()
    expect(strip()).toBe('')
    shown.value = 'page'
    await nextTick()
    expect(strip()).toBe('Refresh')
    w.unmount()
  })
})
