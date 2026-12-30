import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { nextTick, ref } from 'vue'
import type * as model from '@/types/model'
import InboxPage from './InboxPage.vue'

const api = vi.hoisted(() => ({
  ListInboxItems: vi.fn(),
  GetInboxItem: vi.fn(),
  RespondInboxItem: vi.fn(),
  DismissInboxItem: vi.fn<(...args: unknown[]) => Promise<void>>(async () => {}),
}))
const events = vi.hoisted(() => ({ handlers: new Map<string, (e: { data: unknown }) => void>() }))

const phone = vi.hoisted(() => ({ mobile: { value: false }, back: [] as { open: () => boolean; go: () => void }[] }))

vi.mock('@/api/inbox', () => api)
vi.mock('@/composables/useMobile', () => ({
  useMobile: () => phone.mobile,
  usePaneBack: (open: () => boolean, _label: string, go: () => void) => phone.back.push({ open, go }),
}))
vi.mock('@/bindings/app/internal/app/desktop', () => ({ CancelRun: vi.fn() }))
vi.mock('@wailsio/runtime', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  Events: {
    On: (name: string, fn: (e: { data: unknown }) => void) => {
      events.handlers.set(name, fn)
      return () => events.handlers.delete(name)
    },
  },
}))

const DRAFT = `Hi Dana,\n\n## What went wrong\n\nThe export built the whole file in memory.\n\n| Size | Before | Now |\n| --- | --- | --- |\n| 14,212 rows | timed out | 22 s |\n\nBest, Sam`

function item(over: Partial<model.InboxItem> = {}): model.InboxItem {
  return {
    id: 'a',
    key: 'support:1',
    source: 'Support ticket sweep',
    title: 'Reply to Dana about failing CSV exports',
    summary: '',
    body_md: DRAFT,
    links: [{ label: 'Ticket #1', url: 'https://example.com/t/1' }],
    actions: [
      { id: 'send', label: 'Send reply', message: 'Send the draft as written.', style: 'primary' },
      { id: 'skip', label: 'Don’t reply', message: 'Close the ticket.', style: 'danger' },
    ],
    allow_reply: true,
    reply_command: { argv: ['t3', 'thread', 'send', 'thr_1', '-'], cwd: '' },
    done_on_response: false,
    status: 'open',
    created_at: new Date(Date.now() - 6 * 3600_000).toISOString(),
    updated_at: '',
    events: [{ seq: 1, item_id: 'a', kind: 'posted', created_at: new Date().toISOString() }],
    ...over,
  } as model.InboxItem
}

const other = item({ id: 'b', key: '', source: 'CI watcher', title: 'main is red', body_md: 'Flaky `checkout.spec.ts`.', reply_command: undefined, actions: [] })
const done = item({ id: 'c', source: 'CI watcher', title: 'Old question', status: 'done' })

async function open(list: model.InboxItem[] = [item(), other, done]) {
  api.ListInboxItems.mockResolvedValue(list)
  api.GetInboxItem.mockImplementation(async (id: string) => list.find((i) => i.id === id))
  const w = mount(InboxPage, { attachTo: document.body, global: { stubs: { RunPanel: true } } })
  await flushPromises()
  return w
}

beforeEach(() => {
  vi.clearAllMocks()
  phone.mobile = ref(false)
  phone.back = []
  events.handlers.clear()
})

describe('InboxPage', () => {
  it('lists items with their source, description and age, hides done ones, and opens the first', async () => {
    const w = await open()
    const titles = w.findAll('[data-vim-item]').map((b) => b.text())
    expect(titles).toEqual(['Reply to Dana about failing CSV exports', 'main is red'])
    expect(w.text()).toContain('2 open')
    expect(w.text()).toContain('Flaky checkout.spec.ts.')
    expect(w.text()).toContain('6 h ago')

    await w.get('[role="switch"]').trigger('click')
    expect(w.findAll('[data-vim-item]').map((b) => b.text())).toContain('Old question')
  })

  it('renders the whole Markdown body, the links and the reply command', async () => {
    const w = await open()
    const article = w.get('article')
    expect(article.find('h2').text()).toBe('What went wrong')
    expect(article.find('table').text()).toContain('timed out')
    expect(article.text()).toContain('Best, Sam')
    expect(article.get('a[href="https://example.com/t/1"]').text()).toContain('Ticket #1')
    expect(article.text()).not.toContain('Conversation')
    expect(article.text()).toContain('Runs t3 when you respond')
    expect(article.get('details code.block').text()).toBe('t3 thread send thr_1 -')
  })

  it('shows the repo and links to the session that asked', async () => {
    const url = 'https://t3.example/thr_1'
    const w = await open([item({ links: [], repo: 'acme/api', session: { app: 't3', id: 'thr_1', url } })])
    const article = w.get('article')
    expect(article.text()).toContain('acme/api')
    expect(article.get(`a[href="${url}"]`).text()).toBe('Open session')
  })

  it('shows nothing for a session without a URL', async () => {
    const w = await open([item({ session: { app: 't3', id: 'no-link' } })])
    expect(w.get('article').text()).not.toContain('Open session')
    expect(w.get('article').text()).not.toContain('no-link')
    expect(w.findAll('article a')).toHaveLength(1)
  })

  it('filters by source from a row chip and clears the filter', async () => {
    const w = await open()
    const chip = w.findAll('aside button[title="Show only CI watcher"]')[0]
    await chip.trigger('click')
    expect(w.findAll('[data-vim-item]').map((b) => b.text())).toEqual(['main is red'])
    await w.get('button[title="Show every source"]').trigger('click')
    expect(w.findAll('[data-vim-item]')).toHaveLength(2)
  })

  it('sends an action with the typed reply and keeps the item open while its reply command runs', async () => {
    const w = await open()
    api.RespondInboxItem.mockResolvedValue(item({ events: [...item().events, { seq: 2, item_id: 'a', kind: 'response', action_id: 'send', action_label: 'Send reply', text: 'Drop the last line', created_at: new Date().toISOString() }] }))
    await w.get('textarea').setValue('Drop the last line')
    await w.findAll('article button').find((b) => b.text() === 'Send reply')?.trigger('click')
    await flushPromises()
    expect(api.RespondInboxItem).toHaveBeenCalledWith('a', 'send', 'Drop the last line')
    expect(w.get('footer').text()).toContain('Running the reply command…')
    expect((w.get('textarea').element as HTMLTextAreaElement).value).toBe('')
  })

  it('sends a free-text reply alone, and only with text', async () => {
    const w = await open()
    const reply = () => w.findAll('footer button').find((b) => b.text() === 'Reply')
    expect(reply()?.attributes('disabled')).toBeDefined()
    api.RespondInboxItem.mockResolvedValue(item())
    await w.get('textarea').setValue('Make it friendlier')
    await reply()?.trigger('click')
    await flushPromises()
    expect(api.RespondInboxItem).toHaveBeenCalledWith('a', '', 'Make it friendlier')
  })

  it('keeps the post on top and shows the replies under it in order', async () => {
    const at = (min: number) => new Date(Date.now() - min * 60_000).toISOString()
    const w = await open([
      item({
        created_at: at(5),
        events: [
          { seq: 1, item_id: 'a', kind: 'posted', created_at: at(50) },
          { seq: 2, item_id: 'a', kind: 'response', action_label: 'Send reply', text: 'Shorter, *please*', created_at: at(20) },
          { seq: 3, item_id: 'a', kind: 'message', text: 'Here is a **shorter** draft.', created_at: at(5) },
          { seq: 4, item_id: 'a', kind: 'command', created_at: at(4) },
        ] as model.InboxEvent[],
      }),
    ])
    const article = w.get('article')
    expect(article.text()).toContain('Best, Sam')
    expect(article.get('time').text()).toBe('50 min ago')
    const turns = article.findAll('ol > li[data-kind]')
    expect(turns.map((t) => t.attributes('data-kind'))).toEqual(['response', 'message', 'command'])
    expect(turns[0].text()).toContain('You chose “Send reply” and replied')
    expect(turns[0].text()).toContain('Shorter, *please*')
    expect(turns[1].text()).toContain('Agent replied')
    expect(turns[1].get('strong').text()).toBe('shorter')
  })

  it.each([
    ['on the latest reply', ['posted', 'message'], 384],
    ['at the top when a re-post is newer than the reply', ['posted', 'message', 'reposted'], 0],
  ])('opens an item %s', async (_name, kinds, top) => {
    const rect = vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
      return { top: this.matches('[data-kind]') ? 400 : 0 } as DOMRect
    })
    const w = await open([item({ events: kinds.map((kind, i) => ({ seq: i + 1, item_id: 'a', kind, text: 'x', created_at: '' })) as model.InboxEvent[] })])
    expect(w.get('article [data-vim-pane]').element.scrollTop).toBe(top)
    rect.mockRestore()
  })

  it('shows a failed reply command as an alert', async () => {
    const failed = item({
      events: [
        { seq: 1, item_id: 'a', kind: 'response', action_label: 'Send reply', created_at: '' },
        { seq: 2, item_id: 'a', kind: 'command', exit_code: 1, error: 'thread not found', created_at: '' },
      ] as model.InboxEvent[],
    })
    const w = await open([failed])
    expect(w.get('[role="alert"]').text()).toContain('may not have your response')
    expect(w.get('article').text()).toContain('thread not found')
  })

  it('dismisses from the row and from the item, and reloads on inbox:updated', async () => {
    const w = await open()
    await w.get('button[aria-label="Dismiss main is red"]').trigger('click')
    expect(api.DismissInboxItem).toHaveBeenCalledWith('b')
    await w.findAll('footer button').find((b) => b.text() === 'Dismiss')?.trigger('click')
    expect(api.DismissInboxItem).toHaveBeenCalledWith('a')

    api.ListInboxItems.mockResolvedValue([other])
    events.handlers.get('inbox:updated')?.({ data: { item_id: '' } })
    await flushPromises()
    expect(w.findAll('[data-vim-item]').map((b) => b.text())).toEqual(['main is red'])
    expect(w.get('article h1').text()).toBe('main is red')
  })

  it('hides the reply box and composer when the item takes no reply or is done', async () => {
    const w = await open([item({ allow_reply: false }), done])
    expect(w.find('textarea').exists()).toBe(false)
    await w.get('[role="switch"]').trigger('click')
    await w.findAll('[data-vim-item]').find((b) => b.text() === 'Old question')?.trigger('click')
    await flushPromises()
    expect(w.get('article').text()).toContain('This item is done.')
    expect(w.find('footer').exists()).toBe(false)
  })

  it('explains how to post when the inbox is empty', async () => {
    const w = await open([])
    expect(w.text()).toContain('No decisions waiting.')
    expect(w.text()).toContain('gitura inbox post')
  })

  it('offers Retry when the first load fails, and keeps the list when a refresh fails', async () => {
    api.ListInboxItems.mockRejectedValueOnce(new Error('offline'))
    const w = mount(InboxPage, { attachTo: document.body, global: { stubs: { RunPanel: true } } })
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('Could not load the inbox')
    expect(w.text()).toContain('offline')
    expect(w.text()).not.toContain('No decisions waiting.')

    api.ListInboxItems.mockResolvedValueOnce([other])
    api.GetInboxItem.mockResolvedValue(other)
    await w.findAll('button').find((b) => b.text() === 'Retry')?.trigger('click')
    await flushPromises()
    expect(w.findAll('[data-vim-item]').map((b) => b.text())).toEqual(['main is red'])

    api.ListInboxItems.mockRejectedValueOnce(new Error('offline'))
    events.handlers.get('inbox:updated')?.({ data: { item_id: 'x' } })
    await flushPromises()
    expect(w.findAll('[data-vim-item]').map((b) => b.text())).toEqual(['main is red'])
    expect(w.find('[role="alert"]').exists()).toBe(false)
  })

  it('starts on the list on a phone, opens a tapped item, and the back arrow returns to the list', async () => {
    phone.mobile.value = true
    const w = await open()
    expect(w.find('article').exists()).toBe(false)
    expect(w.get('aside').classes()).not.toContain('max-md:hidden')

    await w.findAll('[data-vim-item]').find((b) => b.text() === 'main is red')?.trigger('click')
    await flushPromises()
    expect(w.get('article h1').text()).toBe('main is red')
    expect(w.get('aside').classes()).toContain('max-md:hidden')

    const back = phone.back[0]
    expect(back?.open()).toBe(true)
    back?.go()
    await nextTick()
    expect(back?.open()).toBe(false)
    expect(w.find('article').exists()).toBe(false)
  })
})
