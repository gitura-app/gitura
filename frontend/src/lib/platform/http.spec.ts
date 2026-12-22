import { afterEach, describe, expect, it, vi } from 'vite-plus/test'

describe('BASE', () => {
  afterEach(() => {
    history.replaceState(null, '', '/')
    vi.resetModules()
  })

  it.each([
    ['/', ''],
    ['/ABCDEFGHIJKLMNOPQRSTUVWX23/', '/ABCDEFGHIJKLMNOPQRSTUVWX23'],
    ['/oauth/authorize', ''],
  ])('on %s is "%s"', async (path, base) => {
    vi.resetModules()
    history.replaceState(null, '', path)
    const http = await import('@/lib/platform/http')
    expect(http.BASE).toBe(base)
    expect(http.UI_PREFIX).toBe(`${base}/ui`)
  })
})
