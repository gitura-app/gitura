import { describe, it, expect, vi, beforeEach } from 'vite-plus/test'
import { mount, flushPromises } from '@vue/test-utils'
import { ref, toRaw } from 'vue'

const run = vi.fn()
vi.mock('@/bindings/app/internal/app/desktop', () => ({
  RunCommands: (...a: unknown[]) => run(...a),
}))
vi.mock('@/api/preferences', () => ({ SetToggles: vi.fn(async () => {}) }))

import DiffDraftComment, { type DraftActions } from './DiffDraftComment.vue'
import { commands } from '@/composables/useCommands'
import { setToggle } from '@/composables/useToggles'
import type * as model from '@/types/model'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const draft = { body: 'Rename this', path: 'a.go', line: 3, side: 'RIGHT' } as model.DraftCommentDTO

function mountDraft() {
  const actions = { indexOf: (_d: model.DraftCommentDTO) => 0, update: vi.fn(), remove: vi.fn(async () => {}), ran: vi.fn() } satisfies DraftActions
  const w = mount(DiffDraftComment, {
    props: { draft },
    global: { provide: { [REVIEW_TARGET]: () => ({ local: 1, path: '/repo' }), draftActions: actions, viewerLogin: ref('dev') } },
  })
  return { w, actions }
}

async function runIt(w: ReturnType<typeof mountDraft>['w']) {
  await w.find('button[aria-busy]').trigger('click')
  await flushPromises()
}

describe('DiffDraftComment', () => {
  beforeEach(() => {
    commands.value = [{ name: 'fix', command: 'echo' } as model.CommandDTO]
    run.mockReset()
    run.mockImplementation(async (_names: string[], input: string) => [{ input }])
  })

  it('runs the pending comment and keeps it by default', async () => {
    await setToggle('remove_draft_after_run', false)
    const { w, actions } = mountDraft()
    await runIt(w)
    expect(run).toHaveBeenCalledWith(['fix'], 'Rename this', expect.objectContaining({ path: 'a.go', line: 3 }))
    expect(actions.ran).toHaveBeenCalled()
    expect(actions.remove).not.toHaveBeenCalled()
  })

  it('removes the pending comment after the run starts when the setting is on', async () => {
    await setToggle('remove_draft_after_run', true)
    const { w, actions } = mountDraft()
    await runIt(w)
    expect(actions.remove).toHaveBeenCalledWith(draft)
  })

  it('keeps it when no run started', async () => {
    await setToggle('remove_draft_after_run', true)
    run.mockImplementation(async () => [])
    const { w, actions } = mountDraft()
    await runIt(w)
    expect(actions.ran).not.toHaveBeenCalled()
    expect(actions.remove).not.toHaveBeenCalled()
  })

  it('leaves an identical draft alone when the one it ran was removed while the run started', async () => {
    await setToggle('remove_draft_after_run', true)
    let start!: () => void
    run.mockImplementation((_names: string[], input: string) => new Promise((r) => (start = () => r([{ input }]))))
    const twin = { ...draft } as model.DraftCommentDTO
    let pending = [draft, twin]
    const { w, actions } = mountDraft()
    actions.indexOf = (d: model.DraftCommentDTO) => pending.indexOf(toRaw(d))

    await w.find('button[aria-busy]').trigger('click')
    pending = [twin]
    await w.setProps({ draft: twin })
    // Ignored: the first run is still starting.
    await w.find('button[aria-busy]').trigger('click')
    await flushPromises()
    start()
    await flushPromises()
    expect(actions.remove).not.toHaveBeenCalled()
  })

  it('keeps it when it was edited while the run started', async () => {
    await setToggle('remove_draft_after_run', true)
    run.mockImplementation(async () => [{ input: 'an older text' }])
    const { w, actions } = mountDraft()
    await runIt(w)
    expect(actions.remove).not.toHaveBeenCalled()
  })
})
