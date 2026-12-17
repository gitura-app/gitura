import { describe, it, expect, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import { defineComponent, h, nextTick, ref } from 'vue'

vi.mock('@vueuse/core', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@vueuse/core')>()),
  useMediaQuery: () => ref(true),
}))

const { paneBack, usePaneBack } = await import('./useMobile')

describe('usePaneBack', () => {
  it('hands the arrow back to the outer view when the inner one closes', async () => {
    const stop = ref(true)
    const file = ref(false)
    const Inner = defineComponent({
      setup() {
        usePaneBack(() => file.value, 'Back to files', () => (file.value = false))
        return () => h('div')
      },
    })
    const Outer = defineComponent({
      setup() {
        usePaneBack(() => stop.value, 'Back to stops', () => (stop.value = false))
        return () => h(Inner)
      },
    })
    const wrapper = mount(Outer)
    expect(paneBack.value?.label).toBe('Back to stops')

    file.value = true
    await nextTick()
    expect(paneBack.value?.label).toBe('Back to files')

    paneBack.value?.go()
    await nextTick()
    expect(paneBack.value?.label).toBe('Back to stops')

    wrapper.unmount()
    expect(paneBack.value).toBeNull()
  })
})
