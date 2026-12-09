import { beforeEach, describe, expect, it, vi } from 'vitest'

const { picker, server } = vi.hoisted(() => ({ picker: vi.fn(async () => '/picked'), server: { on: false } }))
vi.mock('@/bindings/gitura/internal/app/app', () => ({ OpenFolderPicker: picker }))
vi.mock('./serverMode', () => ({ serverMode: () => server.on }))

import { folderPrompt, pickFolder } from './pickFolder'

describe('pickFolder', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    folderPrompt.value = null
  })

  it('uses the native picker on desktop', async () => {
    server.on = false
    await expect(pickFolder('Pick', '/home')).resolves.toBe('/picked')
    expect(picker).toHaveBeenCalledWith('Pick', '/home')
    expect(folderPrompt.value).toBeNull()
  })

  it('asks through the folder prompt in server mode', async () => {
    server.on = true
    const picked = pickFolder('Pick', '/home')
    expect(picker).not.toHaveBeenCalled()
    expect(folderPrompt.value).toMatchObject({ title: 'Pick', path: '/home' })
    folderPrompt.value?.resolve('/srv/repo')
    await expect(picked).resolves.toBe('/srv/repo')
  })

  it('cancels an open prompt when another one starts', async () => {
    server.on = true
    const first = pickFolder('First', '')
    void pickFolder('Second', '')
    await expect(first).resolves.toBe('')
    expect(folderPrompt.value?.title).toBe('Second')
  })
})
