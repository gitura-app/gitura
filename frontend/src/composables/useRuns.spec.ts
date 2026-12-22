import { expect, it, describe, vi } from 'vite-plus/test'

const run = vi.hoisted(() => vi.fn(async (..._args: unknown[]) => []))
vi.mock('@/bindings/app/internal/app/desktop', () => ({ RunCommands: run }))

const { runCommands } = await import('./useRuns')

describe('runCommands', () => {
  it('names the PR or the local review session a run is for', async () => {
    const pr = { owner: 'o', repo: 'r', number: 1 }
    await runCommands(pr, ['fix'], 'text', { thread_root_id: 4 })
    await runCommands({ local: 1, path: '/repo' }, ['fix'], 'text', { path: 'a.go' })
    await runCommands({ local: 1, path: '/repo' }, ['fix'], 'text')
    expect(run.mock.calls).toEqual([
      [['fix'], 'text', { thread_root_id: 4, pr }],
      [['fix'], 'text', { path: 'a.go', local_session: 1 }],
      [['fix'], 'text', { local_session: 1 }],
    ])
  })
})
