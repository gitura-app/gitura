import { afterEach, expect, it, vi } from 'vite-plus/test'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { useRefreshKey } from './useRefreshKey'

vi.mock('@/api/preferences', () => ({ GetKeybindings: async () => ({}), SetKeybindings: async () => {} }))

enableAutoUnmount(afterEach)

function press(init: KeyboardEventInit = {}): KeyboardEvent {
  const event = new KeyboardEvent('keydown', { key: 'r', ctrlKey: true, cancelable: true, ...init })
  window.dispatchEvent(event)
  return event
}

it('refreshes every active page once per press and leaves the key to the browser when none is', () => {
  let active = true
  const outer = vi.fn()
  const inner = vi.fn()
  mount({ setup: () => useRefreshKey(outer, () => active), render: () => null })
  mount({ setup: () => useRefreshKey(inner, () => active), render: () => null })

  expect(press().defaultPrevented).toBe(true)
  expect(press({ repeat: true }).defaultPrevented).toBe(true)
  expect(press({ ctrlKey: false }).defaultPrevented).toBe(false)
  expect(outer).toHaveBeenCalledOnce()
  expect(inner).toHaveBeenCalledOnce()

  active = false
  expect(press().defaultPrevented).toBe(false)
  expect(outer).toHaveBeenCalledOnce()
})
