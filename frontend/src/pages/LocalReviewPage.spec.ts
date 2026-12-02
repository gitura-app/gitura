import { describe, expect, it, vi } from 'vitest'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import LocalReviewPage from './LocalReviewPage.vue'

const reloads = vi.hoisted(() => [] as Array<() => void>)
vi.mock('@/bindings/gitura/internal/app/app', () => ({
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

    reloads.shift()!()
    await flushPromises()
    expect(ready).toBe(true)
  })
})
