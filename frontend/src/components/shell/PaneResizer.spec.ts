import { describe, it, expect, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import PaneResizer from './PaneResizer.vue'

describe('PaneResizer', () => {
  it('prevents native text selection when a resize starts', () => {
    const wrapper = mount(PaneResizer, { props: { modelValue: 300, label: 'Resize notes', min: 200, max: 600 } })
    const handle = wrapper.get('[role="separator"]')
    const capture = vi.fn()
    Object.defineProperty(handle.element, 'setPointerCapture', { value: capture })
    const down = new PointerEvent('pointerdown', { bubbles: true, cancelable: true, pointerId: 1, clientX: 300 })
    handle.element.dispatchEvent(down)

    expect(down.defaultPrevented).toBe(true)
    expect(capture).toHaveBeenCalledWith(1)
    wrapper.unmount()
  })

  it.each(['pointerup', 'pointercancel'])('stops resizing on %s', (stopEvent) => {
    const wrapper = mount(PaneResizer, { props: { modelValue: 300, label: 'Resize notes', min: 200, max: 600 } })
    const handle = wrapper.get('[role="separator"]')
    Object.defineProperty(handle.element, 'setPointerCapture', { value: vi.fn() })
    handle.element.dispatchEvent(new PointerEvent('pointerdown', { pointerId: 1, clientX: 300 }))
    handle.element.dispatchEvent(new PointerEvent('pointermove', { pointerId: 1, clientX: 340 }))
    expect(wrapper.emitted('update:modelValue')).toEqual([[340]])
    handle.element.dispatchEvent(new PointerEvent(stopEvent, { pointerId: 1 }))
    handle.element.dispatchEvent(new PointerEvent('pointermove', { pointerId: 1, clientX: 360 }))
    expect(wrapper.emitted('update:modelValue')).toEqual([[340]])
    wrapper.unmount()
  })

  it('still resizes with the arrow keys', async () => {
    const wrapper = mount(PaneResizer, { props: { modelValue: 300, label: 'Resize notes', min: 200, max: 600 } })
    const handle = wrapper.get('[role="separator"]')
    await handle.trigger('keydown', { key: 'ArrowLeft' })
    await handle.trigger('keydown', { key: 'ArrowRight' })
    expect(wrapper.emitted('update:modelValue')).toEqual([[284], [300]])
    wrapper.unmount()
  })
})
