import { describe, it, expect, beforeEach, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { GetKeybindings, SetKeybindings } from '@/bindings/app/internal/app/app'
import { DEFAULT_KEYBINDINGS, bindKey, keyLabel, setBinding, useKeybindings } from './useKeybindings'

vi.mock('@/bindings/app/internal/app/app', () => ({
  GetKeybindings: vi.fn(async () => ({ nextFile: 'n', vimDown: 'v', bogus: 'x' })),
  SetKeybindings: vi.fn(async () => {}),
}))

const key = (k: string, init: KeyboardEventInit = {}) => new KeyboardEvent('keydown', { key: k, ...init })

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

  describe('bindKey', () => {
    let bindings: ReturnType<typeof useKeybindings>['bindings']
    beforeEach(async () => {
      const keybindings = useKeybindings()
      bindings = keybindings.bindings
      await keybindings.reset()
    })

    it('saves a rebind, rejecting modifiers and same-view clashes but allowing cross-view reuse', async () => {
      expect(await bindKey('nextFile', key('j'))).toBeNull()
      expect(bindings.value.nextFile).toBe('j')
      expect(SetKeybindings).toHaveBeenLastCalledWith(expect.objectContaining({ nextFile: 'j' }))
      expect(await bindKey('nextFile', key('k', { ctrlKey: true }))).toMatch(/modifiers/)
      expect(await bindKey('prevFile', key('j'))).toMatch(/Next file/)
      expect(bindings.value.prevFile).toBe('[')
      expect(await bindKey('nextThread', key('j'))).toBeNull()
    })

    it('saves a chord action with its modifiers and rejects a bare key', async () => {
      expect(await bindKey('quickOpen', key('j'))).toMatch(/Ctrl, Alt or Meta/)
      expect(await bindKey('quickOpen', key('k', { ctrlKey: true, shiftKey: true }))).toBeNull()
      expect(bindings.value.quickOpen).toBe('Ctrl+Shift+K')
    })

    it('binds vim keys with Shift, as sequences, and rejects ones that clash or overlap', async () => {
      expect(await bindKey('vimLast', key('E', { shiftKey: true }))).toBeNull()
      expect(bindings.value.vimLast).toBe('E')
      expect(await bindKey('vimDown', key('j', { ctrlKey: true }))).toMatch(/without Ctrl/)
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
      expect(await bindKey('nextFile', key('j'))).toMatch(/disk full/)
      expect(bindings.value.nextFile).toBe(']')
    })
  })
})
