import { describe, expect, it, vi } from 'vite-plus/test'
import { pending } from './act'

describe('pending', () => {
  it('is busy while the action runs and drops a second press', async () => {
    let finish = () => {}
    const run = vi.fn(() => new Promise<void>((resolve) => (finish = resolve)))
    const { busy, start } = pending(run)

    const first = start()
    expect(busy.value).toBe(true)
    await start()
    expect(run).toHaveBeenCalledOnce()

    finish()
    await first
    expect(busy.value).toBe(false)
  })

  it('clears the flag when the action throws', async () => {
    const { busy, start } = pending(() => Promise.reject(new Error('no')))
    await expect(start()).rejects.toThrow('no')
    expect(busy.value).toBe(false)
  })
})
