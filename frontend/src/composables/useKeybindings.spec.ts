import { describe, it, expect, beforeEach, vi } from 'vite-plus/test'
import { flushPromises } from '@vue/test-utils'
import { GetKeybindings, SetKeybindings } from '@/api/preferences'
import { DEFAULT_KEYBINDINGS, keyFor, keyLabel, setBinding, useKeybindings, type KeybindingAction } from './useKeybindings'

vi.mock('@/api/preferences', () => ({
  GetKeybindings: vi.fn(async () => ({ nextFile: 'n', vimDown: 'v', bogus: 'x' })),
  SetKeybindings: vi.fn(async () => {}),
}))

const key = (k: string, init: KeyboardEventInit = {}) => new KeyboardEvent('keydown', { key: k, ...init })

async function bindKey(action: KeybindingAction, event: KeyboardEvent): Promise<string | null> {
  const stroke = keyFor(action, event)
  return typeof stroke === 'string' ? setBinding(action, stroke) : stroke.error
}

describe('useKeybindings', () => {
  // Don't call useKeybindings() in a describe body: it loads once, at collection, and Vitest clears mock history before each test.
  it('merges saved bindings over defaults, dropping unknown actions and new defaults that take a saved key', async () => {
    const { bindings } = useKeybindings()
    await flushPromises()
    expect(GetKeybindings).toHaveBeenCalledOnce()
    // The saved map predates nextChange (n, taken by Next file) and toggleViewed (v, taken by a vim key).
    expect(bindings.value).toEqual({ ...DEFAULT_KEYBINDINGS, nextFile: 'n', vimDown: 'v', nextChange: '', toggleViewed: '' })
    expect(bindings.value).not.toHaveProperty('bogus')
  })

  describe('binding a key', () => {
    let bindings: ReturnType<typeof useKeybindings>['bindings']
    beforeEach(async () => {
      const keybindings = useKeybindings()
      bindings = keybindings.bindings
      await keybindings.reset()
    })

    it('saves a rebind, rejecting same-view clashes but allowing cross-view reuse', async () => {
      expect(await bindKey('nextFile', key('x'))).toBeNull()
      expect(bindings.value.nextFile).toBe('x')
      expect(SetKeybindings).toHaveBeenLastCalledWith(expect.objectContaining({ nextFile: 'x' }))
      expect(await bindKey('prevFile', key('x'))).toMatch(/Next file/)
      expect(bindings.value.prevFile).toBe('[')
      expect(await bindKey('nextThread', key('x'))).toBeNull()
      // A guided review has Files or Conversation open inside it.
      expect(await bindKey('nextStop', key('x'))).toMatch(/Next file/)
      expect(await setBinding('toggleResolved', 'Alt+]')).toMatch(/Next stop/)
    })

    it('takes a single key, a held one or a sequence for any action', async () => {
      expect(await bindKey('quickOpen', key('o'))).toBeNull()
      expect(await bindKey('nextFile', key('k', { ctrlKey: true, shiftKey: true }))).toBeNull()
      expect(await bindKey('prevFile', key('ArrowUp', { shiftKey: true }))).toBeNull()
      expect(await setBinding('merge', 'Ctrl+W m')).toBeNull()
      expect(bindings.value).toMatchObject({ quickOpen: 'o', nextFile: 'Ctrl+Shift+K', prevFile: 'Shift+ArrowUp', merge: 'Ctrl+W m' })
    })

    it('rejects keys that clash, overlap or press buttons', async () => {
      expect(await bindKey('vimLast', key('E', { shiftKey: true }))).toBeNull()
      expect(bindings.value.vimLast).toBe('E')
      expect(await bindKey('nextFile', key('j'))).toMatch(/Next row/)
      expect(await bindKey('nextFile', key('Enter'))).toMatch(/Enter/)
      expect(await bindKey('vimDown', key(' '))).toMatch(/Space/)
      expect(await setBinding('vimUp', 'j')).toMatch(/Next row/)
      expect(await setBinding('vimUp', 'g')).toMatch(/overlaps g g, used for First row/)
      expect(await setBinding('vimBack', 'g t x')).toMatch(/overlaps g t/)
      expect(await setBinding('vimBack', 'z q')).toBeNull()
      expect(await bindKey('vimHalfDown', key('k', { ctrlKey: true }))).toMatch(/Open a pull request/)
      expect(await bindKey('vimLeave', key('x'))).toMatch(/Escape/)
      expect(await bindKey('vimLeave', key('[', { ctrlKey: true }))).toBeNull()
      expect(bindings.value.vimLeave).toBe('Ctrl+[')
    })

    it('unbinds a key, leaving it free for another action', async () => {
      expect(await setBinding('vimDown', '')).toBeNull()
      expect(await setBinding('vimUp', '')).toBeNull()
      expect(bindings.value).toMatchObject({ vimDown: '', vimUp: '' })
      expect(await setBinding('vimLast', 'j')).toBeNull()
      expect(keyLabel('')).toBe('')
    })

    it('labels keys case-sensitively, sequences step by step', () => {
      expect(keyLabel('g T')).toBe('g T')
      expect(keyLabel(' ')).toBe('Space')
      expect(keyLabel('Escape')).toBe('Esc')
    })

    it('keeps the old binding when saving fails', async () => {
      vi.mocked(SetKeybindings).mockRejectedValueOnce(new Error('settings: save: disk full'))
      expect(await bindKey('nextFile', key('x'))).toMatch(/disk full/)
      expect(bindings.value.nextFile).toBe(']')
    })
  })
})
