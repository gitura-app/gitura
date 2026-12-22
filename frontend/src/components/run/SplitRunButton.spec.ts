import { expect, it, describe, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'
import type * as model from '@/types/model'
import SplitRunButton from './SplitRunButton.vue'

const run = vi.hoisted(() => vi.fn())
vi.mock('@/bindings/app/internal/app/desktop', () => ({ RunCommands: run }))
const toastError = vi.hoisted(() => vi.fn())
vi.mock('vue-sonner', () => ({ toast: { error: toastError } }))

describe('SplitRunButton', () => {
  it('says why a command did not start, and can be pressed again', async () => {
    run.mockRejectedValueOnce(new Error('github: 502')).mockResolvedValueOnce([{ input: 'x' }])
    const w = mount(SplitRunButton, {
      props: { commands: [{ name: 'fix', command: 'echo' } as model.CommandDTO], kind: 'comment', input: 'x' },
      global: { provide: { [REVIEW_TARGET]: () => ({ local: 4, path: '/repo' }) } },
    })
    await w.get('button[aria-busy]').trigger('click')
    await flushPromises()
    expect(toastError).toHaveBeenCalledWith('Could not run the command: github: 502')
    expect(w.emitted('ran')).toBeUndefined()

    await w.get('button[aria-busy]').trigger('click')
    await flushPromises()
    expect(run).toHaveBeenLastCalledWith(['fix'], 'x', expect.objectContaining({ local_session: 4 }))
    expect(w.emitted('ran')).toHaveLength(1)
  })
})
