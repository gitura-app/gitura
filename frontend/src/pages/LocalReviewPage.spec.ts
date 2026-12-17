import { describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { StartLocalReview } from '@/bindings/app/internal/app/desktop'
import LocalReviewPage from './LocalReviewPage.vue'

const reloads = vi.hoisted(() => [] as Array<() => void>)
vi.mock('@/bindings/app/internal/app/desktop', () => ({
  StartLocalReview: vi.fn(async () => 1),
  StopLocalReview: vi.fn(async () => {}),
}))
vi.mock('@/composables/useCommands', () => ({ loadCommands: vi.fn(async () => {}) }))
vi.mock('@wailsio/runtime', () => ({ Events: { On: () => () => {} } }))

const DiffReviewView = defineComponent({
  setup(_, { expose }) {
    expose({ reload: () => new Promise<void>((resolve) => reloads.push(resolve)) })
    return () => null
  },
})

describe('LocalReviewPage', () => {
  it('is active by default and follows explicit visibility changes', async () => {
    const w = mount(LocalReviewPage, {
      props: { path: '/repo' },
      global: { stubs: { DiffReviewView, RunPanel: true, teleport: true } },
    })
    await flushPromises()

    expect(w.getComponent(DiffReviewView).vm.$attrs.active).toBe(true)
    await w.setProps({ shown: false })
    expect(w.getComponent(DiffReviewView).vm.$attrs.active).toBe(false)
    await w.setProps({ shown: true })
    expect(w.getComponent(DiffReviewView).vm.$attrs.active).toBe(true)
    w.unmount()
  })

  it('is ready once a new stop has reset the scope and its files have loaded', async () => {
    const w = mount(LocalReviewPage, {
      props: { path: '/repo', base: 'merge-base', stopId: 'a' },
      global: { stubs: { DiffReviewView, RunPanel: true, teleport: true } },
    })
    await flushPromises()

    await w.setProps({ base: 'HEAD', stopId: 'b' })
    let ready = false
    void (w.vm as unknown as { ready: () => Promise<void> }).ready().then(() => (ready = true))
    await flushPromises()
    expect(reloads).toHaveLength(1)
    expect(ready).toBe(false)

    reloads.shift()?.()
    await flushPromises()
    expect(ready).toBe(true)
  })

  it('starts again on the scope a new stop set while the first start was on its way', async () => {
    let finish!: (id: number) => void
    vi.mocked(StartLocalReview).mockClear().mockImplementationOnce(() => new Promise((resolve) => (finish = resolve)) as never)
    const w = mount(LocalReviewPage, {
      props: { path: '/repo', base: 'HEAD', stopId: 'a' },
      global: { stubs: { DiffReviewView, RunPanel: true, teleport: true } },
    })
    await flushPromises()
    await w.setProps({ base: 'merge-base', stopId: 'b' })
    finish(1)
    await flushPromises()
    expect(vi.mocked(StartLocalReview).mock.calls).toEqual([['/repo', 'HEAD'], ['/repo', 'merge-base']])
  })
})
