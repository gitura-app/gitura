import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises } from '@vue/test-utils'

const { openURL, server } = vi.hoisted(() => ({ openURL: vi.fn(async () => {}), server: { on: false } }))
vi.mock('@wailsio/runtime', () => ({ Browser: { OpenURL: openURL } }))
vi.mock('./serverBuild', () => ({ serverBuild: () => server.on }))

import { openExternal } from './openExternal'

describe('openExternal', () => {
  beforeEach(() => vi.clearAllMocks())

  it('opens the system browser on desktop', async () => {
    server.on = false
    const open = vi.spyOn(window, 'open')
    openExternal('https://github.com/o/r/pull/1')
    await flushPromises()
    expect(openURL).toHaveBeenCalledWith('https://github.com/o/r/pull/1')
    expect(open).not.toHaveBeenCalled()
  })

  it('opens a new tab in the server build', () => {
    server.on = true
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    openExternal('https://github.com/o/r/pull/1')
    expect(open).toHaveBeenCalledWith('https://github.com/o/r/pull/1', '_blank', 'noopener,noreferrer')
    expect(openURL).not.toHaveBeenCalled()
  })
})
