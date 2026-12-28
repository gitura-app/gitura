import { describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import WindowControls from './WindowControls.vue'

const runtime = vi.hoisted(() => ({ Window: { Close: vi.fn() }, Application: { Quit: vi.fn() } }))
vi.mock('@/lib/platform/desktop', () => ({
  wails: async () => runtime,
  desktop: async () => ({ WindowButtons: async () => ['close'] }),
}))

describe('WindowControls', () => {
  it('closes the window instead of quitting, so Close to tray can keep the app running', async () => {
    const wrapper = mount(WindowControls)
    await flushPromises()
    await wrapper.get('[aria-label="Close window"]').trigger('click')
    await flushPromises()
    expect(runtime.Window.Close).toHaveBeenCalledOnce()
    expect(runtime.Application.Quit).not.toHaveBeenCalled()
  })
})
