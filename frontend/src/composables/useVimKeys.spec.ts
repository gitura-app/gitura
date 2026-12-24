import { describe, it, expect, beforeEach, afterEach, vi } from 'vite-plus/test'
import { flushPromises } from '@vue/test-utils'
import { effectScope, nextTick, type EffectScope } from 'vue'
import { useVimKeys, type VimActions } from './useVimKeys'
import { useShortcuts } from './useShortcuts'
import { DEFAULT_KEYBINDINGS, useKeybindings, type Keybindings } from './useKeybindings'

vi.mock('@/api/preferences', () => ({ GetKeybindings: async () => ({}), SetKeybindings: async () => {} }))

const press = (key: string, init: KeyboardEventInit = {}) =>
  (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }))
const focused = () => document.activeElement?.id
function byId(id: string): HTMLElement {
  const el = document.getElementById(id)
  if (!el) throw new Error(`no #${id}`)
  return el
}

describe('useVimKeys', () => {
  let scope: EffectScope
  let actions: VimActions
  const rebind = (keys: Partial<Keybindings>) => (useKeybindings().bindings.value = { ...DEFAULT_KEYBINDINGS, ...keys })

  beforeEach(async () => {
    useKeybindings()
    await flushPromises()
    rebind({})
    // jsdom lays nothing out, so every element would count as hidden.
    Object.defineProperty(HTMLElement.prototype, 'getClientRects', { configurable: true, value: () => [new DOMRect()] })
    document.body.innerHTML = `
      <nav data-vim-pane id="rail"><button data-vim-item id="r1"></button><button data-vim-item id="r2" aria-current="page"></button></nav>
      <main>
        <section data-vim-pane id="list">
          <input id="filter" />
          <button data-vim-item id="a"></button><button data-vim-item id="b"></button><button data-vim-item id="c"></button>
        </section>
        <ul data-vim-pane role="tree" id="tree"><li role="treeitem" tabindex="0" id="t1"></li></ul>
      </main>`
    actions = { search: vi.fn(), back: vi.fn(), tab: vi.fn() }
    scope = effectScope()
    scope.run(() => useVimKeys(actions))
  })
  afterEach(() => scope.stop())

  it('starts in the first pane with rows, then steps through its rows with j, k, gg and G', () => {
    press('j')
    expect(focused()).toBe('a')
    expect(byId('a').hasAttribute('data-vim-focus')).toBe(true)
    press('j')
    expect(byId('a').hasAttribute('data-vim-focus')).toBe(false)
    expect(byId('b').hasAttribute('data-vim-focus')).toBe(true)
    press('j')
    press('j')
    expect(focused()).toBe('c')
    press('k')
    expect(focused()).toBe('b')
    press('g')
    press('g')
    expect(focused()).toBe('a')
    press('G')
    expect(focused()).toBe('c')
  })

  it('hands hjkl to the focused widget as arrow keys and stops when it takes them', () => {
    const seen: string[] = []
    const tree = byId('tree')
    tree.addEventListener('keydown', (e) => {
      seen.push(e.key)
      if (e.key === 'ArrowDown') e.preventDefault()
    })
    byId('t1').focus()
    press('j')
    press('h')
    expect(seen).toEqual(['j', 'ArrowDown', 'h', 'ArrowLeft'])
    expect(focused()).toBe('t1')
  })

  it('enters the rows of a pane that was focused before they loaded', () => {
    const tree = byId('tree')
    byId('t1').remove()
    byId('b').focus()
    press('l', { ctrlKey: true })
    expect(focused()).toBe('tree')
    tree.innerHTML = '<li role="treeitem" tabindex="0" id="t2"></li>'
    press('j')
    expect(focused()).toBe('t2')
  })

  it('moves between panes with Ctrl+H and Ctrl+L, back to where focus was', () => {
    byId('b').focus()
    press('l', { ctrlKey: true })
    expect(focused()).toBe('t1')
    press('h', { ctrlKey: true })
    expect(focused()).toBe('b')
    press('h', { ctrlKey: true })
    expect(focused()).toBe('r2')
  })

  it('leaves text fields alone, and Escape returns from one to its pane', () => {
    byId('filter').focus()
    expect(press('j')).toBe(true)
    expect(focused()).toBe('filter')
    press('Escape')
    expect(focused()).toBe('a')
  })

  it('runs the global commands, and yields a key bound to a shortcut of the open view', () => {
    byId('a').focus()
    press('g')
    press('T')
    press('/')
    press('q')
    expect(actions.tab).toHaveBeenCalledWith(-1)
    expect(actions.search).toHaveBeenCalledOnce()
    expect(actions.back).toHaveBeenCalledOnce()
    rebind({ nextFile: 'j' })
    let files = true
    const nextFile = vi.fn()
    scope.run(() => useShortcuts({ nextFile }, { active: () => files }))
    press('j')
    expect(nextFile).toHaveBeenCalledOnce()
    expect(focused()).toBe('a')
    files = false
    press('j')
    expect(focused()).toBe('b')
  })

  it('drops the first key of a sequence once the second is too late', () => {
    vi.useFakeTimers({ toFake: ['Date', 'performance'] })
    try {
      byId('a').focus()
      press('g')
      vi.advanceTimersByTime(1000)
      press('t')
      expect(actions.tab).not.toHaveBeenCalled()
      press('g')
      press('t')
      expect(actions.tab).toHaveBeenCalledWith(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('does nothing for a key left unbound', () => {
    byId('a').focus()
    rebind({ vimDown: '' })
    expect(press('j')).toBe(true)
    expect(focused()).toBe('a')
  })

  it('repeats a motion by the count typed before it, and forgets the count after another key', async () => {
    byId('a').focus()
    press('2')
    press('j')
    await flushPromises()
    await nextTick()
    expect(focused()).toBe('c')
    press('2')
    press('y')
    press('k')
    await flushPromises()
    expect(focused()).toBe('b')
  })

  it('caps a count instead of dropping its first digits', async () => {
    const nextFile = vi.fn()
    scope.run(() => useShortcuts({ nextFile }))
    for (const key of ['1', '0', '0', ']']) press(key)
    await flushPromises()
    expect(nextFile).toHaveBeenCalledTimes(99)
  })

  it('stops repeating once the view it started in is left', async () => {
    let active = true
    const nextFile = vi.fn(() => { active = false })
    scope.run(() => useShortcuts({ nextFile }, { active: () => active }))
    const other = vi.fn()
    press('3')
    press(']')
    scope.run(() => useShortcuts({ nextFile: other }))
    await flushPromises()
    expect(nextFile).toHaveBeenCalledOnce()
    expect(other).not.toHaveBeenCalled()
  })

  it('drops a sequence when focus moves before it ends', () => {
    rebind({ merge: 'Ctrl+W m' })
    const merge = vi.fn()
    scope.run(() => useShortcuts({ merge }))
    press('w', { ctrlKey: true })
    byId('filter').focus()
    expect(press('m')).toBe(true)
    expect(merge).not.toHaveBeenCalled()
  })

  it('passes h and l to the open view as arrow keys when nothing is focused', () => {
    const prevThread = vi.fn()
    scope.run(() => useShortcuts({ prevThread }))
    press('h')
    expect(prevThread).toHaveBeenCalledOnce()
  })

  it('runs a held key or a sequence it starts while typing, and no plain one', () => {
    rebind({ merge: 'Ctrl+W m', toggleViewed: 'r r' })
    const [merge, toggleViewed] = [vi.fn(), vi.fn()]
    scope.run(() => useShortcuts({ merge, toggleViewed }))
    byId('filter').focus()
    expect(press('r')).toBe(true)
    press('r')
    expect(press('m')).toBe(true)
    press('w', { ctrlKey: true })
    expect(press('m')).toBe(false)
    expect(merge).toHaveBeenCalledOnce()
    expect(toggleViewed).not.toHaveBeenCalled()
  })

  it('follows a sequence of any length, and a shorter one begun inside it', () => {
    rebind({ merge: 'x y z', toggleViewed: 'y r' })
    const [merge, toggleViewed] = [vi.fn(), vi.fn()]
    scope.run(() => useShortcuts({ merge, toggleViewed }))
    for (const key of ['x', 'y', 'z']) press(key)
    expect(merge).toHaveBeenCalledOnce()
    for (const key of ['x', 'y', 'r']) press(key)
    expect(toggleViewed).toHaveBeenCalledOnce()
  })

  it('scrolls the scroller a pane marks, not the first one in it', () => {
    const tree = byId('tree')
    tree.innerHTML = '<div id="s1" style="overflow-y:auto"></div><div id="s2" data-vim-scroll style="overflow-y:auto"></div>'
    const scrolled: string[] = []
    for (const id of ['s1', 's2']) {
      const el = byId(id)
      Object.defineProperty(el, 'scrollHeight', { value: 1000 })
      Object.defineProperty(el, 'clientHeight', { value: 400 })
      el.scrollBy = () => scrolled.push(id)
    }
    tree.tabIndex = -1
    tree.focus()
    press('d', { ctrlKey: true })
    expect(scrolled).toEqual(['s2'])
  })

  it('follows rebound keys, sequences and chords included', () => {
    rebind({ vimDown: 'x', vimFirst: 'z z', vimNextPane: 'Alt+L', vimLeave: 'Ctrl+[' })
    byId('a').focus()
    expect(press('j')).toBe(true)
    press('x')
    expect(focused()).toBe('b')
    press('z')
    press('z')
    expect(focused()).toBe('a')
    press('l', { altKey: true })
    expect(focused()).toBe('t1')
    byId('filter').focus()
    expect(press('Escape')).toBe(true)
    press('[', { ctrlKey: true })
    expect(focused()).toBe('a')
  })
})
