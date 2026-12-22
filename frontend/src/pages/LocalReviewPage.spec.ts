import { describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { StartLocalReview } from '@/bindings/app/internal/app/desktop'
import LocalReviewPage from './LocalReviewPage.vue'
import { useReviewTarget } from '@/composables/useReviewTarget'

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
  it('makes the session it started the target, and follows it when the scope starts another', async () => {
    let target: (() => unknown) | undefined
    const Child = defineComponent((_, { expose }) => {
      target = useReviewTarget()
      expose({ reload: async () => {} })
      return () => null
    })
    vi.mocked(StartLocalReview).mockResolvedValueOnce(5).mockResolvedValueOnce(6)
    const w = mount(LocalReviewPage, { props: { path: '/repo', base: 'HEAD', stopId: 'a' }, global: { stubs: { DiffReviewView: Child, RunPanel: true, teleport: true } } })
    await flushPromises()
    expect(target?.()).toEqual({ local: 5, path: '/repo' })
    await w.setProps({ base: 'merge-base', stopId: 'b' })
    await flushPromises()
    expect(target?.()).toEqual({ local: 6, path: '/repo' })
    w.unmount()
  })

  it('offers to open the checkout again only when the closed session is still its own', async () => {
    const w = mount(LocalReviewPage, {
      props: { path: '/repo', base: 'HEAD', stopId: 'a' },
      global: { stubs: { DiffReviewView, RunPanel: true, teleport: true } },
    })
    await flushPromises()
    let restarted!: (id: number) => void
    vi.mocked(StartLocalReview).mockImplementationOnce(() => new Promise((resolve) => (restarted = resolve)) as never)
    await w.setProps({ base: 'merge-base', stopId: 'b' })
    // The backend closed session 1 for the one it is about to answer with.
    w.getComponent(DiffReviewView).vm.$emit('closed', 1)
    await flushPromises()
    restarted(2)
    await flushPromises()
    expect(w.text()).not.toContain('no longer open')

    w.getComponent(DiffReviewView).vm.$emit('closed', 2)
    await flushPromises()
    expect(w.text()).toContain('This checkout is no longer open. Retry to open it again.')
    vi.mocked(StartLocalReview).mockResolvedValueOnce(3)
    await w.findAll('button').find((b) => b.text() === 'Retry')?.trigger('click')
    await flushPromises()
    expect(w.text()).not.toContain('no longer open')
    w.unmount()
    reloads.length = 0
  })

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

  it('keeps the reason a restart failed over the note that the old session closed', async () => {
    vi.mocked(StartLocalReview).mockResolvedValueOnce(1)
    const w = mount(LocalReviewPage, {
      props: { path: '/repo', base: 'HEAD', stopId: 'a' },
      global: { stubs: { DiffReviewView, RunPanel: true, teleport: true } },
    })
    await flushPromises()
    let fail!: (err: Error) => void
    vi.mocked(StartLocalReview).mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)) as never)
    await w.setProps({ base: 'merge-base', stopId: 'b' })
    w.getComponent(DiffReviewView).vm.$emit('closed', 1)
    await flushPromises()
    fail(new Error('git: not a repository'))
    await flushPromises()
    expect(w.text()).toContain('git: not a repository')
    w.unmount()
  })
})
