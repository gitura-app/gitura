import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { DOMWrapper, flushPromises, mount } from '@vue/test-utils'
import type * as model from '@/types/model'
import GrillPage from './GrillPage.vue'

const api = vi.hoisted(() => ({
  GetGrill: vi.fn(),
  SendGrill: vi.fn<(...args: unknown[]) => Promise<void>>(async () => {}),
  AskGrill: vi.fn<(...args: unknown[]) => Promise<void>>(async () => {}),
  StageGrillAction: vi.fn<(...args: unknown[]) => Promise<void>>(async () => {}),
  OpenGrillDoc: vi.fn<(...args: unknown[]) => Promise<void>>(async () => {}),
}))

vi.mock('@/bindings/app/internal/app/desktop', () => ({ OpenGrillDoc: api.OpenGrillDoc }))
vi.mock('@/api/grill', () => ({
  GetGrill: api.GetGrill,
  SendGrill: api.SendGrill,
  AskGrill: api.AskGrill,
  StageGrillAction: api.StageGrillAction,
  UnstageGrillAction: vi.fn(async () => {}),
  DiscardGrillQuestion: vi.fn(async () => {}),
  ExploreGrill: vi.fn(async () => {}),
  VisualizeGrill: vi.fn(async () => {}),
  SetGrillSubagent: vi.fn(async () => {}),
}))
const phone = vi.hoisted(() => ({ on: false }))
vi.mock('@/composables/useMobile', async (importOriginal) => {
  const { ref } = await import('vue')
  return { ...(await importOriginal<object>()), useMobile: () => ref(phone.on) }
})
const events = vi.hoisted(() => ({ handlers: new Map<string, (e: { data: unknown }) => void>() }))
vi.mock('@wailsio/runtime', async (importOriginal) => ({
  ...(await importOriginal<object>()),
  Events: {
    On: (name: string, fn: (e: { data: unknown }) => void) => {
      events.handlers.set(name, fn)
      return () => events.handlers.delete(name)
    },
  },
}))
const toastError = vi.hoisted(() => vi.fn())
vi.mock('vue-sonner', () => ({ toast: { error: toastError } }))

function session(over: Partial<model.GrillSession> = {}): model.GrillSession {
  const q = (id: string, status: string, answer: model.GrillAnswer | null = null) => ({
    id,
    round: 1,
    title: `Question ${id}`,
    body: 'Context.',
    level: 'check',
    level_reason: 'high stakes, clear answer',
    options: [
      { key: 'A', text: 'First', ratings: { ux: 'good', risk: 'poor' } },
      { key: 'B', text: 'Second' },
    ],
    rec: { option: 'A', why: 'Because.' },
    status,
    answer,
    updated: false,
    explore: [],
    exploring: false,
    messages: [],
  })
  return {
    id: 'g',
    topic: 'Habits',
    intent: 'Track habits.',
    doc: 'docs/design.md',
    project: '/p',
    status: 'open',
    note: '',
    settled: true,
    use_subagent: true,
    axes: [{ key: 'ux', name: 'UX' }, { key: 'risk', name: 'Risk' }],
    terms: [],
    questions: [q('q1', 'open'), q('q2', 'answered', { kind: 'accept' })],
    visual: { kind: '', version: 0, note: '', html: '', out_of_date: false, drawing: false, messages: [] },
    staged: [],
    listen_until: new Date(Date.now() + 60_000).toISOString(),
    working: false,
    working_since: '',
    pending: [],
    handled_seq: 0,
    last_seq: 0,
    created_at: '',
    updated_at: '',
    ...over,
  } as model.GrillSession
}

async function open(g: model.GrillSession) {
  api.GetGrill.mockResolvedValue(g)
  const w = mount(GrillPage, { props: { grillId: 'g' }, attachTo: document.body })
  await flushPromises()
  return w
}

// The main action is teleported into the title strip, outside the page's own DOM.
const buttonNamed = (text: string) => new DOMWrapper(document.body).findAll('button').find((b) => b.text().includes(text))

describe('GrillPage', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    document.body.innerHTML = '<div id="title-strip-actions"></div>'
    phone.on = false
  })

  it('starts on the question list on a phone and opens a question when tapped', async () => {
    phone.on = true
    const w = await open(session())
    expect(w.find('h2').exists()).toBe(false)
    await w.findAll('nav button').find((b) => b.text() === 'Question q2')?.trigger('click')
    expect(w.find('h2').text()).toBe('Question q2')
    w.unmount()
  })

  it('keeps a loaded grill on screen when a refresh fails, and closes once the grill is gone', async () => {
    const w = await open(session())
    api.GetGrill.mockRejectedValueOnce(new Error('offline'))
    events.handlers.get('grill:updated')?.({ data: { session_id: 'g' } })
    await flushPromises()
    expect(toastError).toHaveBeenCalledWith('Could not refresh the grill: offline')
    expect(w.find('h2').text()).toBe('Question q1')
    expect(w.emitted('close')).toBeUndefined()

    api.GetGrill.mockRejectedValueOnce(new Error('notfound: no such design grill or question'))
    events.handlers.get('grill:updated')?.({ data: { session_id: 'g' } })
    await flushPromises()
    expect(w.emitted('close')).toHaveLength(1)
    w.unmount()
  })

  it('selects the first open question and stages a picked option', async () => {
    const w = await open(session())
    expect(w.find('h2').text()).toBe('Question q1')
    await buttonNamed('Second')?.trigger('click')
    expect(api.StageGrillAction).toHaveBeenCalledWith('g', expect.objectContaining({ type: 'answer', question_id: 'q1', answer: { kind: 'option', option: 'B' } }))
  })

  it('sends staged changes from the split button', async () => {
    const staged = [{ id: 's1', type: 'answer', question_id: 'q1', answer: { kind: 'accept' } }]
    const w = await open(session({ staged }))
    // Every question has an answer once the staged one goes out, so writing the doc is the main action.
    expect(buttonNamed('Send and finish grill')).toBeTruthy()
    const w2 = await open(session({ staged: [{ id: 's1', type: 'note', question_id: 'q1', text: 'why?' }] }))
    await buttonNamed('Send 1 to agent')?.trigger('click')
    expect(api.SendGrill).toHaveBeenCalledWith('g', false)
    w.unmount()
    w2.unmount()
  })

  it('asks before writing the design doc and warns about open questions', async () => {
    const w = await open(session({ questions: session().questions.map((q) => ({ ...q, status: 'answered', answer: { kind: 'accept' } })) }))
    await buttonNamed('Finish grill')?.trigger('click')
    expect(document.body.textContent).toContain('and ends the grill.')
    expect(document.body.textContent).not.toContain('no answer yet')
    await new DOMWrapper(document.body).findAll('button').filter((b) => b.text().includes('Finish grill')).at(-1)?.trigger('click')
    expect(api.SendGrill).toHaveBeenCalledWith('g', true)
    w.unmount()
  })

  it('asks for another round until the agent says the design is settled', async () => {
    const w = await open(session({ settled: false, questions: session().questions.map((q) => ({ ...q, status: 'answered', answer: { kind: 'accept' } })) }))
    await buttonNamed('Ask for more questions')?.trigger('click')
    expect(api.SendGrill).toHaveBeenCalledWith('g', false)
    w.unmount()
  })

  it('returns focus to More actions after cancelling a dialog the menu opened', async () => {
    const w = await open(session())
    const more = new DOMWrapper(document.body).get('button[aria-label="More actions"]')
    await more.trigger('click')
    await flushPromises()
    await new DOMWrapper(document.body).findAll('[role="menuitem"]').find((i) => i.text() === 'Finish grill now')?.trigger('click')
    await flushPromises()
    await buttonNamed('Cancel')?.trigger('click')
    await vi.waitFor(() => expect(document.activeElement).toBe(more.element))
    w.unmount()
  })

  it('shows working while an agent handles a send, and warns when nobody listens', async () => {
    const since = new Date().toISOString()
    const working = await open(session({ working: true, working_since: since }))
    expect(buttonNamed('Working…')?.attributes('disabled')).toBeDefined()
    working.unmount()
    const alone = await open(session({ listen_until: '' }))
    expect(alone.find('[title^="No agent is listening."]').exists()).toBe(true)
    alone.unmount()
  })

  it('asks the agent now with the typed question', async () => {
    const w = await open(session())
    await w.find('textarea#ask-q1').setValue('What breaks with B?')
    await buttonNamed('Ask now')?.trigger('click')
    expect(api.AskGrill).toHaveBeenCalledWith('g', 'q1', 'What breaks with B?')
    w.unmount()
  })

  it('shows the agent note in place of the intent', async () => {
    const w = await open(session({ note: 'Round two covers the rest.' }))
    expect(w.text()).toContain('Round two covers the rest.')
    expect(w.text()).not.toContain('Track habits.')
    w.unmount()
  })

  it('adds visual feedback from the composer at the foot of the feedback pane', async () => {
    const w = await open(session({ visual: { kind: 'screen', version: 1, note: '', html: '<p>v1</p>', out_of_date: false, drawing: false, messages: [] } }))
    await buttonNamed('Visualize')?.trigger('click')
    await flushPromises()
    const box = w.get('textarea[aria-label="Feedback on the visual"]')
    expect(box.element.closest('footer')).toBe(w.get('aside[aria-label="Feedback on the visual"] [data-slot="scroll-area-viewport"] footer').element)
    await box.setValue('Move the streak left')
    await box.trigger('keydown', { key: 'Enter' })
    expect(api.StageGrillAction).not.toHaveBeenCalled()
    await box.trigger('keydown', { key: 'Enter', ctrlKey: true })
    expect(api.StageGrillAction).toHaveBeenCalledWith('g', expect.objectContaining({ type: 'visual_feedback', text: 'Move the streak left' }))
    w.unmount()
  })

  it('asks for a first visual without leaving the questions', async () => {
    const w = await open(session())
    await buttonNamed('Visualize')?.trigger('click')
    await flushPromises()
    const { VisualizeGrill } = await import('@/api/grill')
    expect(VisualizeGrill).toHaveBeenCalledWith('g')
    expect(buttonNamed('Visualize')?.attributes('disabled')).toBeDefined()
    expect(w.find('section[aria-label="Visual"]').exists()).toBe(false)
    w.unmount()
  })

  it('opens the visual pane on a failed first draw to show why', async () => {
    const failed = { seq: 1, author: 'agent', body: 'The page would not render.', created_at: '' }
    const w = await open(session({ visual: { kind: '', version: 0, note: '', html: '', out_of_date: false, drawing: false, messages: [failed] } }))
    await buttonNamed('Visualize')?.trigger('click')
    await flushPromises()
    expect(w.get('aside[aria-label="Feedback on the visual"]').text()).toContain('The page would not render.')
    w.unmount()
  })

  it('opens the design doc once finished', async () => {
    const w = await open(session({ status: 'finished' }))
    await buttonNamed('Open design doc')?.trigger('click')
    await flushPromises()
    expect(api.OpenGrillDoc).toHaveBeenCalledWith('g')
    w.unmount()
  })
})
