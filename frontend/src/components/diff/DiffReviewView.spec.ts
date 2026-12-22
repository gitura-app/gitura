import { describe, it, expect, vi, beforeEach } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h, reactive } from 'vue'
import type * as model from '@/types/model'
import type { UnsentComments } from '@/lib/diff/diffLayout'
import type { ReviewTarget } from '@/types/pr'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const bindings = vi.hoisted(() => ({ GetCommands: vi.fn(async () => [{ name: 'fix', command: 'echo' }]), GetDefaultCommands: vi.fn(async () => ({})), RunCommands: vi.fn() }))
vi.mock('@/bindings/app/internal/app/desktop', () => bindings)
const api = vi.hoisted(() => ({
  DiscardPendingReview: vi.fn(),
  SubmoduleDrafts: vi.fn(),
  SyncPendingReview: vi.fn(),
  SubmitReview: vi.fn(),
  PostImmediateComment: vi.fn(),
  AddDraftComment: vi.fn(),
  GetPRFiles: vi.fn(),
  GetFileDiff: vi.fn(),
  GetViewedFiles: vi.fn(),
}))
const toastError = vi.hoisted(() => vi.fn())

vi.mock('@/api/pr', () => api)
vi.mock('@/api/preferences', () => ({
  GetToggles: () => Promise.resolve({}),
  GetKeybindings: () => Promise.resolve({}),
}))
vi.mock('vue-sonner', () => ({ toast: Object.assign(vi.fn(), { error: toastError }) }))

const { default: DiffReviewView } = await import('./DiffReviewView.vue')
const { default: DiffFileSidebar } = await import('./DiffFileSidebar.vue')
const { fileKey } = await import('@/lib/diff/fileTree')

const pr = { owner: 'o', repo: 'r', number: 1 }
const draft = (path: string): model.DraftCommentDTO => ({ path, body: 'x', line: 1, side: 'RIGHT' })
const subDraft = (path: string): model.DraftCommentDTO => ({ ...draft(path), submodule: 'lib' })
const pending = (...comments: model.DraftCommentDTO[]): model.PendingReviewDTO => ({ review_id: 0, comments, has_pending: true, head_sha: '' })
const subDrafts: model.SubmoduleDraftsDTO[] = [{ path: 'lib', pr: 'o/lib#3', pr_url: 'https://github.com/o/lib/pull/3', to_pr: 1, folded: 0 }]

// Renders the notices DiffReviewView fills in, so they can be read.
const FileViewStub = defineComponent({ setup: (_, { slots }) => () => h('div', slots.notices?.()) })

function mountView(headSha = '', extra: { threads?: model.CommentThreadDTO[] } = {}, target: ReviewTarget = pr) {
  return mount(DiffReviewView, {
    props: { threads: [], showThreads: true, isOwnPr: false, headSha, active: true, unsentComments: reactive(new Map()) as UnsentComments, ...extra },
    global: { provide: { [REVIEW_TARGET]: () => target }, stubs: { DiffFileSidebar: true, DiffFileView: FileViewStub } },
    attachTo: document.body,
  })
}

async function openDialog(label = 'Finish review') {
  const wrapper = mountView()
  await flushPromises()
  await wrapper.findAll('button').find((b) => b.text().includes(label))?.trigger('click')
  await flushPromises()
  const submit = () => [...document.body.querySelectorAll('button')].find((b) => b.textContent?.includes('Submit'))
  return { wrapper, submit }
}

describe('DiffReviewView submit dialog', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.SyncPendingReview.mockResolvedValue(pending(subDraft('lib/a.c'), draft('main.go')))
    api.SubmoduleDrafts.mockResolvedValue(subDrafts)
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
  })

  it('keeps Submit off while the submodule choices load, and after a failed load until a retry gets them', async () => {
    let fail!: (err: Error) => void
    api.SubmoduleDrafts.mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)))
    const { wrapper, submit } = await openDialog()
    expect(submit()?.disabled).toBe(true)

    fail(new Error('github: 502'))
    await flushPromises()
    expect(document.body.querySelector('[role="alert"]')?.textContent).toContain('github: 502')
    expect(submit()?.disabled).toBe(true)

    const retry = [...document.body.querySelectorAll<HTMLButtonElement>('[role="alert"] button')].find((b) => b.textContent?.includes('Retry'))
    retry?.click()
    await flushPromises()
    expect(document.body.querySelector('[role="alert"]')).toBeNull()
    expect(submit()?.disabled).toBe(false)
    expect(api.SubmoduleDrafts.mock.calls).toEqual([[pr, false], [pr, true]])
    wrapper.unmount()
  })

  it('waits for the first sync of the pending review before listing drafts and their submodule choices', async () => {
    let sync!: (r: model.PendingReviewDTO) => void
    api.SyncPendingReview.mockImplementationOnce(() => new Promise((resolve) => (sync = resolve)))
    const { wrapper, submit } = await openDialog('Review changes')
    expect(api.SubmoduleDrafts).not.toHaveBeenCalled()
    expect(submit()?.disabled).toBe(true)

    sync(pending(subDraft('lib/a.c'), draft('main.go')))
    await flushPromises()
    expect(api.SubmoduleDrafts).toHaveBeenCalledTimes(1)
    expect(document.body.textContent).toContain('2 pending comments')
    expect(document.body.querySelector('[data-submodule="lib"]')).not.toBeNull()
    expect(submit()?.disabled).toBe(false)
    wrapper.unmount()
  })

  it('looks up a submodule PR again past the backoff when the user retries a failed lookup', async () => {
    api.SubmoduleDrafts.mockResolvedValueOnce([{ path: 'lib', to_pr: 0, folded: 1, pr_unknown: true }])
    const { wrapper } = await openDialog()
    document.body.querySelector<HTMLButtonElement>('[data-submodule="lib"] button')?.click()
    await flushPromises()
    expect(api.SubmoduleDrafts.mock.calls).toEqual([[pr, false], [pr, true]])
    wrapper.unmount()
  })

  it('neither checks submodule drafts nor holds Submit when no pending draft is on a submodule file', async () => {
    api.SyncPendingReview.mockResolvedValue(pending(draft('main.go')))
    const { wrapper, submit } = await openDialog()
    expect(api.SubmoduleDrafts).not.toHaveBeenCalled()
    expect(document.body.textContent).not.toContain('Checking the comments on submodule files')
    expect(submit()?.disabled).toBe(false)
    wrapper.unmount()
  })

  it('reloads the files after a submit, for the Viewed marks checking the submodule PRs again moved', async () => {
    const { wrapper, submit } = await openDialog()
    api.SubmitReview.mockResolvedValueOnce({})
    const before = api.GetPRFiles.mock.calls.length
    submit()?.click()
    await flushPromises()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(before + 1)
    wrapper.unmount()
  })

  it('reloads the drafts merged from GitHub after a submit found the pending review changed there, counting none it lost as posted', async () => {
    const { wrapper, submit } = await openDialog()
    const changed = 'conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, check them and submit again'
    api.SubmitReview.mockRejectedValueOnce(new Error(changed))
    // GitHub deleted the comment on main.go; the submodule draft was not posted.
    api.SyncPendingReview.mockResolvedValueOnce(pending(subDraft('lib/a.c')))

    submit()?.click()
    await flushPromises()
    expect(toastError).toHaveBeenCalledWith('Could not submit the review: ' + changed, {})
    expect(document.body.textContent).toContain('1 pending comment')
    wrapper.unmount()
  })

  it('still says a submodule draft was posted when the submit then found the pending review changed on GitHub', async () => {
    const { wrapper, submit } = await openDialog()
    const changed = 'conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, check them and submit again'
    api.SubmitReview.mockRejectedValueOnce(new Error(changed))
    api.SyncPendingReview.mockResolvedValueOnce(pending(draft('main.go')))

    submit()?.click()
    await flushPromises()
    expect(toastError).toHaveBeenCalledWith('Could not submit the review: ' + changed, { description: expect.stringContaining('already posted') })
    wrapper.unmount()
  })

  it('reloads the drafts after a failed submit and says when some were already posted', async () => {
    const { wrapper, submit } = await openDialog()
    api.SubmitReview.mockRejectedValueOnce(new Error('github: 422'))
    api.SyncPendingReview.mockResolvedValueOnce(pending(draft('main.go')))

    submit()?.click()
    await flushPromises()
    expect(api.SubmitReview).toHaveBeenCalledWith(pr, expect.objectContaining({
      submodules: [{ path: 'lib', pr: 'o/lib#3', to_pr: 1, folded: 0, mode: 'review', verdict: 'COMMENT', body: '' }],
    }))
    // Read after the reload: the submodule drafts all went, so there is nothing left to look up.
    expect(api.SubmoduleDrafts).toHaveBeenCalledTimes(1)
    expect(toastError).toHaveBeenCalledWith('Could not submit the review: github: 422', { description: expect.stringContaining('already posted') })
    expect(document.body.textContent).toContain('1 pending comment')
    expect(document.body.textContent).not.toContain('Comments on submodule files')
    wrapper.unmount()
  })

  it('labels a draft on a submodule pointer row apart from one on the file at its path', async () => {
    api.SyncPendingReview.mockResolvedValue(pending({ ...draft('vendor'), pointer: true }, draft('vendor')))
    const { wrapper } = await openDialog()
    const rows = [...document.body.querySelectorAll('[role="dialog"] ul li')].map((li) => li.textContent ?? '')
    expect(rows.map((r) => r.includes('(submodule pointer)'))).toEqual([true, false])
    wrapper.unmount()
  })

  it('scrolls the pending comments with the dialog body, not in a box of their own', async () => {
    const { wrapper } = await openDialog()
    const scrollers = [...document.body.querySelectorAll('[role="dialog"] .overflow-y-auto')]
    expect(scrollers).toHaveLength(1)
    expect(scrollers[0].querySelector('ul')?.textContent).toContain('main.go')
    wrapper.unmount()
  })

  it('lays out the text box under the verdict, then the submodule choices, then the pending comments', async () => {
    const { wrapper } = await openDialog()
    const parts = document.body.querySelectorAll('[role="dialog"] :is(textarea[aria-label="Review body"], [data-submodule="lib"], ul)')
    expect([...parts].map((el) => el.tagName === 'TEXTAREA' ? 'text' : el.tagName === 'UL' ? 'pending' : 'submodule')).toEqual(['text', 'submodule', 'pending'])
    wrapper.unmount()
  })

  it('holds the verdict and text an unsettled earlier submit sent, read-only', async () => {
    api.SyncPendingReview.mockResolvedValue({ ...pending(draft('main.go')), in_flight_review: { verdict: 'APPROVE', body: 'sent' } })
    const { wrapper } = await openDialog()
    const body = document.body.querySelector<HTMLTextAreaElement>('textarea[aria-label="Review body"]')
    expect([body?.value, body?.disabled]).toEqual(['sent', true])
    const radios = [...document.body.querySelectorAll<HTMLInputElement>('input[name="verdict"]')]
    expect(radios.filter((r) => r.checked).map((r) => r.value)).toEqual(['APPROVE'])
    expect(radios.every((r) => r.disabled)).toBe(true)
    expect(document.body.textContent).toContain('An earlier submit may have reached GitHub; submit again to settle it.')
    wrapper.unmount()
  })

  it('offers Discard for an unsettled earlier submit even with no drafts left', async () => {
    const discard = (w: ReturnType<typeof mountView>) => w.find('button[aria-label="Discard pending review"]').element.closest('[inert]')
    api.SyncPendingReview.mockResolvedValue({ review_id: 0, comments: [], has_pending: false, head_sha: '' })
    const idle = mountView()
    await flushPromises()
    expect(discard(idle)).not.toBeNull()
    idle.unmount()

    api.SyncPendingReview.mockResolvedValue({ review_id: 0, comments: [], has_pending: false, head_sha: '', in_flight_review: { verdict: 'APPROVE', body: '' } })
    const wrapper = mountView()
    await flushPromises()
    expect(discard(wrapper)).toBeNull()
    wrapper.unmount()
  })

  it('keeps Submit off with a reason when the review would reach GitHub empty', async () => {
    api.SyncPendingReview.mockResolvedValue(pending({ ...draft('lib/a.c'), submodule: 'lib' }))
    const { wrapper, submit } = await openDialog()
    expect(submit()?.disabled).toBe(false)

    document.body.querySelector<HTMLInputElement>('input[name="verdict"][value="REQUEST_CHANGES"]')?.click()
    await flushPromises()
    expect(submit()?.disabled).toBe(true)
    expect(document.body.querySelector('[data-slot="dialog-footer"]')?.textContent).toContain('every comment goes to a submodule PR')

    const body = document.body.querySelector<HTMLTextAreaElement>('textarea[aria-label="Review body"]')
    if (body) body.value = 'Please fix'
    body?.dispatchEvent(new Event('input'))
    await flushPromises()
    expect(submit()?.disabled).toBe(false)
    expect(document.body.textContent).not.toContain('every comment goes to a submodule PR')
    wrapper.unmount()
  })

  it('reloads the files once a retried lookup finds the submodule PR the file list could not', async () => {
    api.GetPRFiles.mockResolvedValue([{ filename: 'lib', status: 'submodule', submodule: 'lib', submodule_pr_unknown: true, additions: 0, deletions: 0, viewed: false }])
    const { wrapper } = await openDialog()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(2)

    api.SubmoduleDrafts.mockResolvedValueOnce([{ ...subDrafts[0], pr: undefined, pr_unknown: true }])
    await wrapper.findAll('button').find((b) => b.text().includes('Finish review'))?.trigger('click')
    await flushPromises()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('reloads the files once the drafts find a submodule PR opened after the file list loaded', async () => {
    api.GetPRFiles.mockResolvedValue([{ filename: 'lib', status: 'submodule', submodule: 'lib', additions: 0, deletions: 0, viewed: false }])
    const { wrapper } = await openDialog()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('reloads the files once a recheck finds the submodule PR retargeted, its Viewed routing moved', async () => {
    api.GetPRFiles.mockResolvedValue([{ filename: 'lib', status: 'submodule', submodule: 'lib', submodule_pr: 'o/lib#3', additions: 0, deletions: 0, viewed: false }])
    api.SubmoduleDrafts.mockResolvedValue([{ ...subDrafts[0], rerouted: true }])
    const { wrapper } = await openDialog()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('reloads the files once a retried lookup confirms the submodule has no PR', async () => {
    api.GetPRFiles.mockResolvedValue([{ filename: 'lib', status: 'submodule', submodule: 'lib', submodule_pr_unknown: true, additions: 0, deletions: 0, viewed: false }])
    api.SubmoduleDrafts.mockResolvedValue([{ path: 'lib', to_pr: 0, folded: 1 }])
    const { wrapper } = await openDialog()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('hands the sent drafts back with the token their submitting carried', async () => {
    const { wrapper, submit } = await openDialog()
    api.SubmitReview.mockResolvedValueOnce({})
    submit()?.click()
    await flushPromises()
    const token = wrapper.emitted<[symbol]>('submitting')?.[0][0]
    expect(typeof token).toBe('symbol')
    expect(wrapper.emitted('sent')?.[0]).toEqual([token, [subDraft('lib/a.c'), draft('main.go')]])
    wrapper.unmount()
  })
})

describe('DiffReviewView Viewed label', () => {
  const p = { filename: 'lib', status: 'submodule', submodule: 'lib', submodule_pr: 'o/lib#3', additions: 0, deletions: 0, viewed: false }
  const file = (filename: string, extra: Partial<model.PRFileDTO> = {}) => ({ filename, repo: 'lib', submodule: 'lib', status: 'modified', additions: 1, deletions: 0, viewed: false, ...extra })

  beforeEach(() => {
    vi.clearAllMocks()
    api.SyncPendingReview.mockResolvedValue(pending())
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    // The pointer is viewed, so the view opens on the submodule's file.
    api.GetViewedFiles.mockResolvedValue({ files: [{ path: 'lib', pointer: true }] })
  })

  it('says gitura only for a file whose Viewed mark the backend keeps locally, not for one in the submodule PR', async () => {
    api.GetPRFiles.mockResolvedValue([file('lib/out.c', { viewed_local: true }), p])
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('Viewed (gitura only)')
    expect(wrapper.find('[title="Kept in gitura only: this file is outside o/lib#3"]').exists()).toBe(true)
    wrapper.unmount()

    api.GetPRFiles.mockResolvedValue([file('lib/in.c'), p])
    const inPR = mountView()
    await flushPromises()
    expect(inPR.text()).not.toContain('gitura only')
    expect(inPR.text()).toContain('Comments can go to o/lib#3 when you submit; Viewed syncs there')
    inPR.unmount()
  })
})

describe('DiffReviewView files sharing a path', () => {
  it('shows each file only the drafts written on it', async () => {
    vi.clearAllMocks()
    const own = { filename: 'lib/a.txt', status: 'removed', additions: 0, deletions: 1, viewed: false }
    const inner = { filename: 'lib/a.txt', repo: 'lib', submodule: 'lib', status: 'added', additions: 1, deletions: 0, viewed: false }
    api.GetPRFiles.mockResolvedValue([own, { filename: 'lib', status: 'submodule', submodule: 'lib', additions: 1, deletions: 1, viewed: false }, inner])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SyncPendingReview.mockResolvedValue(pending({ ...draft('lib/a.txt'), body: 'own' }, { ...draft('lib/a.txt'), submodule: 'lib', body: 'inner' }))
    const wrapper = mountView()
    await flushPromises()
    const shownDrafts = () => (wrapper.findComponent(FileViewStub).vm.$attrs.drafts as model.DraftCommentDTO[]).map((d) => d.body)
    expect(shownDrafts()).toEqual(['own'])

    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(inner))
    await flushPromises()
    expect(api.GetFileDiff).toHaveBeenLastCalledWith(pr, 'lib', 'lib/a.txt', false)
    expect(shownDrafts()).toEqual(['inner'])
    wrapper.unmount()
  })
})

describe('DiffReviewView pending review on an earlier head', () => {
  const main = { filename: 'main.go', status: 'modified', additions: 1, deletions: 0, viewed: false }
  const inner = { filename: 'lib/a.c', repo: 'lib', submodule: 'lib', status: 'modified', additions: 1, deletions: 0, viewed: false }

  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([main, { filename: 'lib', status: 'submodule', submodule: 'lib', additions: 0, deletions: 0, viewed: false }, inner])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SyncPendingReview.mockResolvedValue({ ...pending(draft('main.go'), subDraft('lib/a.c')), head_sha: 'old' })
  })

  it('marks only the PR\'s own files stale, leaving submodule drafts to their range', async () => {
    const wrapper = mountView('new')
    await flushPromises()
    const stale = () => wrapper.findComponent(FileViewStub).vm.$attrs['drafts-stale']
    expect(stale()).toBe(true)

    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(inner))
    await flushPromises()
    expect(stale()).toBe(false)
    wrapper.unmount()
  })

  it('reloads the files after a comment is posted now', async () => {
    api.PostImmediateComment.mockResolvedValue({ html_url: '' })
    const wrapper = mountView('new')
    await flushPromises()
    const before = api.GetPRFiles.mock.calls.length
    const post = wrapper.findComponent(FileViewStub).vm.$attrs['post-comment'] as (c: model.DraftCommentDTO, m: 'immediate') => Promise<boolean>
    expect(await post(subDraft('lib/a.c'), 'immediate')).toBe(true)
    await flushPromises()
    expect(api.GetPRFiles).toHaveBeenCalledTimes(before + 1)
    wrapper.unmount()
  })
})

describe('DiffReviewView nested submodule pointer', () => {
  const lib = { filename: 'lib', status: 'submodule', submodule: 'lib', submodule_range: 'aaaaaaa..bbbbbbb', additions: 0, deletions: 0, viewed: false }
  const vendor = { filename: 'lib/vendor', repo: 'lib', status: 'submodule', submodule: 'lib/vendor', submodule_range: 'ccccccc..ddddddd', additions: 0, deletions: 0, viewed: false }

  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([lib, vendor])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SubmoduleDrafts.mockResolvedValue([])
    api.SyncPendingReview.mockResolvedValue(pending({ ...draft('lib/vendor'), submodule: 'lib', pointer: true }))
  })

  it('keeps forms pinned to the head and range the shown diff was loaded at until a refresh reloads it', async () => {
    const wrapper = mountView('old')
    await flushPromises()
    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(vendor))
    await flushPromises()
    const pin = () => [wrapper.findComponent(FileViewStub).vm.$attrs['head-sha'], wrapper.findComponent(FileViewStub).vm.$attrs['submodule-range']]
    expect(pin()).toEqual(['old', 'aaaaaaa..bbbbbbb'])

    let diff!: (d: object) => void
    api.GetFileDiff.mockImplementationOnce(() => new Promise((resolve) => (diff = resolve)))
    api.GetPRFiles.mockResolvedValue([{ ...lib, submodule_range: 'aaaaaaa..eeeeeee' }, vendor])
    await wrapper.setProps({ headSha: 'new' })
    const reloading = wrapper.vm.reload()
    await flushPromises()
    expect(pin()).toEqual(['old', 'aaaaaaa..bbbbbbb'])

    diff({ hunks: [] })
    await reloading
    await flushPromises()
    expect(pin()).toEqual(['new', 'aaaaaaa..eeeeeee'])
    wrapper.unmount()
  })

  it('opens a guided focus that names a submodule pointer on its pointer row', async () => {
    const wrapper = mountView()
    await flushPromises()
    api.GetFileDiff.mockClear()
    expect(await wrapper.vm.showFocus({ path: 'lib', side: 'RIGHT' })).toBe(true)
    await flushPromises()
    expect(api.GetFileDiff).toHaveBeenLastCalledWith(pr, '', 'lib', true)
    expect(await wrapper.vm.showFocus({ path: 'missing', side: 'RIGHT' })).toBe(false)
    wrapper.unmount()
  })

  it('pins comments on the pointer row to the range of the submodule holding it', async () => {
    const wrapper = mountView()
    await flushPromises()
    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(vendor))
    await flushPromises()
    expect(wrapper.findComponent(FileViewStub).vm.$attrs['submodule-range']).toBe('aaaaaaa..bbbbbbb')
    wrapper.unmount()
  })

  async function openVendor(extra: Parameters<typeof mountView>[1] = {}) {
    const wrapper = mountView('', extra)
    await flushPromises()
    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(vendor))
    await flushPromises()
    return wrapper
  }

  it('explains a Viewed mark kept in gitura by the PR of the submodule holding the pointer', async () => {
    api.GetPRFiles.mockResolvedValue([{ ...lib, submodule_pr: 'o/lib#3' }, { ...vendor, viewed_local: true, submodule_pr_unknown: true }])
    const wrapper = await openVendor()
    expect(wrapper.find('[title="Kept in gitura only: this file is outside o/lib#3"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows the parent PR\'s threads on a top-level pointer row but not on a nested one', async () => {
    const thread = (path: string): model.CommentThreadDTO => ({ root_id: 1, review_id: 1, node_id: '', comments: [], resolved: false, path, line: 1, side: 'RIGHT', outdated: false })
    const wrapper = await openVendor({ threads: [thread('lib'), thread('lib/vendor')] })
    const shownThreads = () => (wrapper.findComponent(FileViewStub).vm.$attrs.threads as model.CommentThreadDTO[]).map((t) => t.path)
    expect(shownThreads()).toEqual([])

    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(lib))
    await flushPromises()
    expect(shownThreads()).toEqual(['lib'])
    wrapper.unmount()
  })

  it('hides the synced pending review\'s comments from threads, which show as its drafts', async () => {
    api.SyncPendingReview.mockResolvedValue({ ...pending(draft('lib')), review_id: 9 })
    const comment = (id: number, review_id: number) => ({ id, review_id }) as model.ReviewCommentDTO
    const thread = (root_id: number, comments: model.ReviewCommentDTO[]): model.CommentThreadDTO =>
      ({ root_id, review_id: 1, node_id: '', comments, resolved: false, path: 'lib', line: 1, side: 'RIGHT', outdated: false })
    const wrapper = mountView('', { threads: [thread(1, [comment(1, 9)]), thread(2, [comment(2, 1), comment(3, 9)])] })
    await flushPromises()
    wrapper.findComponent(DiffFileSidebar).vm.$emit('select', fileKey(lib))
    await flushPromises()
    const shown = wrapper.findComponent(FileViewStub).vm.$attrs.threads as model.CommentThreadDTO[]
    expect(shown.map((t) => [t.root_id, t.comments.map((c) => c.id)])).toEqual([[2, [2]]])
    wrapper.unmount()
  })

  it("counts the parent PR's unresolved threads only on rows of the parent repository", async () => {
    const thread = (path: string): model.CommentThreadDTO => ({ root_id: 1, review_id: 1, node_id: '', comments: [], resolved: false, path, line: 1, side: 'RIGHT', outdated: false })
    const wrapper = mountView('', { threads: [thread('lib'), thread('lib/vendor')] })
    await flushPromises()
    const counts = wrapper.findComponent(DiffFileSidebar).props('commentCounts') as Record<string, number>
    expect([lib, vendor].map((f) => counts[fileKey(f)] ?? 0)).toEqual([1, 0])
    wrapper.unmount()
  })

  it('lists a draft on the pointer row as still in the PR', async () => {
    const { wrapper } = await openDialog()
    expect(document.body.querySelector('[role="dialog"] ul')?.textContent).toContain('lib/vendor')
    expect(document.body.textContent).not.toContain('file no longer in this PR')
    wrapper.unmount()
  })
})

describe('DiffReviewView rendered head', () => {
  const file = { filename: 'a.go', status: 'modified', additions: 1, deletions: 0, viewed: false }

  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([file])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SubmoduleDrafts.mockResolvedValue([])
    api.SyncPendingReview.mockResolvedValue(null)
  })

  it('names the head of the diff on screen, and none while a refresh reloads it or after it failed', async () => {
    const wrapper = mountView('old')
    expect(wrapper.vm.renderedHead).toBe('')
    await flushPromises()
    expect(wrapper.vm.renderedHead).toBe('old')

    let diff!: (d: object) => void
    api.GetFileDiff.mockImplementationOnce(() => new Promise((resolve) => (diff = resolve)))
    await wrapper.setProps({ headSha: 'new' })
    const reloading = wrapper.vm.reload()
    await flushPromises()
    // The old diff is still up while the new head reloads.
    expect(wrapper.vm.renderedHead).toBe('')
    diff({ hunks: [] })
    await reloading
    await flushPromises()
    expect(wrapper.vm.renderedHead).toBe('new')

    api.GetPRFiles.mockRejectedValueOnce(new Error('github: 502'))
    await wrapper.setProps({ headSha: 'newer' })
    await wrapper.vm.reload().catch(() => {})
    await flushPromises()
    // A failed reload leaves the last diff up, at no known head.
    expect(wrapper.vm.renderedHead).toBe('')
    wrapper.unmount()
  })
})

describe('DiffReviewView file bar', () => {
  const file = { filename: 'src/deep/a.go', status: 'modified', additions: 3, deletions: 1, changes: 4, viewed: false }
  const commentOnFile = vi.fn()
  const Stub = defineComponent({ setup: (_, { expose }) => { expose({ commentOnFile, focus: () => {} }); return () => h('div') } })

  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([file])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SubmoduleDrafts.mockResolvedValue([])
    api.SyncPendingReview.mockResolvedValue(null)
  })

  it('holds the shown file in the one bar: status, path with its position, changes, comment and Viewed', async () => {
    const wrapper = mount(DiffReviewView, {
      props: { threads: [], showThreads: true, isOwnPr: false, headSha: '', active: true, unsentComments: reactive(new Map()) as UnsentComments },
      global: { provide: { [REVIEW_TARGET]: () => pr }, stubs: { DiffFileSidebar: true, DiffFileView: Stub } },
      attachTo: document.body,
    })
    await flushPromises()
    const bar = wrapper.find('.min-h-10')
    expect(bar.text()).toContain('Modified')
    expect(bar.text()).toContain('src/deep/')
    expect(bar.text()).toContain('a.go')
    expect(bar.text()).toContain('File 1 of 1')
    expect(bar.text()).toContain('+3')
    expect(bar.find('#viewed-toggle').exists()).toBe(true)
    await bar.find('button[aria-label="Comment on this file"]').trigger('click')
    expect(commentOnFile).toHaveBeenCalledOnce()
    wrapper.unmount()
  })
})

describe('DiffReviewView settling before a switch', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.SubmoduleDrafts.mockResolvedValue([])
    api.SyncPendingReview.mockResolvedValue(null)
  })

  it('waits for a comment box still posting, then counts it if the post failed', async () => {
    const unsent = reactive(new Map()) as UnsentComments
    const wrapper = mount(DiffReviewView, {
      props: { threads: [], showThreads: true, isOwnPr: false, headSha: '', active: true, unsentComments: unsent },
      global: { provide: { [REVIEW_TARGET]: () => pr }, stubs: { DiffFileSidebar: true, DiffFileView: FileViewStub } },
    })
    await flushPromises()
    const entry = { target: {} as never, body: 'x', sending: true }
    unsent.set('a.go', entry)
    let done = false
    void wrapper.vm.draftsSettled().then(() => (done = true))
    await flushPromises()
    expect(done).toBe(false)
    entry.sending = false
    unsent.set('a.go', { ...entry })
    await flushPromises()
    expect(done).toBe(true)
    expect(wrapper.vm.unsentCount()).toBe(1)
    wrapper.unmount()
  })
})

describe('DiffReviewView submitted head', () => {
  it('sends the head of the diff on screen, also when loading a later one failed', async () => {
    vi.clearAllMocks()
    api.SyncPendingReview.mockResolvedValue(pending(draft('main.go')))
    api.GetPRFiles.mockResolvedValue([{ filename: 'main.go', status: 'modified', additions: 1, deletions: 0, viewed: false }])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    api.SubmitReview.mockResolvedValue({})
    const wrapper = mountView('old')
    await flushPromises()
    api.GetPRFiles.mockRejectedValueOnce(new Error('github: 502'))
    api.GetFileDiff.mockRejectedValueOnce(new Error('github: 502'))
    await wrapper.setProps({ headSha: 'new' })
    await wrapper.vm.reload().catch(() => {})
    await wrapper.findAll('button').find((b) => b.text().includes('Finish review'))?.trigger('click')
    await flushPromises()
    ;[...document.body.querySelectorAll('button')].find((b) => b.textContent?.includes('Submit'))?.click()
    await flushPromises()
    expect(api.SubmitReview).toHaveBeenCalledWith(pr, expect.objectContaining({ head_sha: 'old' }))
    wrapper.unmount()
  })
})

describe('DiffReviewView leaving', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.SubmoduleDrafts.mockResolvedValue([])
    api.SyncPendingReview.mockResolvedValue(pending(draft('main.go')))
  })

  it("counts a local review's pending drafts as lost, and not a PR's, which the backend keeps", async () => {
    const onPR = mountView()
    const onLocal = mountView('', {}, { local: 1, path: '/repo' })
    await flushPromises()
    expect([onPR.vm.unsentCount(), onLocal.vm.unsentCount()]).toEqual([0, 1])
    onPR.unmount()
    onLocal.unmount()
  })

  it('waits for a review being submitted, so its comments are still reported as sent', async () => {
    let finish!: (r: object) => void
    api.SubmitReview.mockImplementationOnce(() => new Promise((resolve) => (finish = resolve)))
    const { wrapper, submit } = await openDialog()
    submit()?.click()
    let settled = false
    void wrapper.vm.draftsSettled().then(() => (settled = true))
    await flushPromises()
    expect(settled).toBe(false)
    finish({})
    await flushPromises()
    expect(wrapper.emitted('sent')).toHaveLength(1)
    expect(settled).toBe(true)
    wrapper.unmount()
  })
})

describe('DiffReviewView sending local comments', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.SyncPendingReview.mockResolvedValue(pending(draft('main.go')))
    api.DiscardPendingReview.mockResolvedValue(undefined)
    bindings.RunCommands.mockResolvedValue([{ input: 'x' }])
  })

  async function send() {
    const wrapper = mountView('', {}, { local: 4, path: '/repo' })
    await flushPromises()
    await wrapper.findAll('button').find((b) => b.text().includes('Send comments'))?.trigger('click')
    await flushPromises()
    ;[...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find((b) => b.textContent?.includes('Send to fix'))?.click()
    await flushPromises()
    return wrapper
  }

  it('names its session, and reports comments it could not clear apart from the run, which started', async () => {
    api.DiscardPendingReview.mockRejectedValueOnce(new Error('db: locked'))
    const wrapper = await send()
    expect(bindings.RunCommands).toHaveBeenCalledWith(['fix'], expect.any(String), { local_session: 4 })
    expect(wrapper.emitted('sent')).toHaveLength(1)
    expect(wrapper.emitted('ran')).toHaveLength(1)
    expect(toastError).toHaveBeenCalledOnce()
    expect(toastError.mock.calls[0][0]).toContain('The command has your comments')
    wrapper.unmount()
  })

  it.each([
    ['is refused', () => bindings.RunCommands.mockRejectedValueOnce(new Error('conflict: this checkout is no longer open')), 'no longer open'],
    ['is gone', () => bindings.RunCommands.mockResolvedValueOnce([]), 'fix is no longer in Settings'],
  ])('keeps the comments when the command %s', async (_, arrange, reason) => {
    arrange()
    const wrapper = await send()
    expect(toastError).toHaveBeenCalledWith(expect.stringContaining(reason))
    expect(api.DiscardPendingReview).not.toHaveBeenCalled()
    expect(wrapper.emitted('sent')).toBeUndefined()
    wrapper.unmount()
  })
})

describe('DiffReviewView on a checkout that closed', () => {
  const checkout = { local: 4, path: '/repo' }
  const gone = new Error('conflict: this checkout is no longer open')

  beforeEach(() => {
    vi.clearAllMocks()
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
    api.SyncPendingReview.mockResolvedValue(pending())
  })

  async function addDraft(wrapper: ReturnType<typeof mountView>): Promise<{ saved: Promise<boolean>; fail: () => void }> {
    let fail!: () => void
    api.AddDraftComment.mockImplementationOnce(() => new Promise((_, reject) => (fail = () => reject(gone))))
    const post = wrapper.findComponent(FileViewStub).vm.$attrs['post-comment'] as (c: model.DraftCommentDTO, m: 'draft') => Promise<boolean>
    const saved = post(draft('a.go'), 'draft')
    await flushPromises()
    return { saved, fail }
  }

  it('names the closed session to the page, without an error of its own', async () => {
    api.GetPRFiles.mockRejectedValue(gone)
    const wrapper = mountView('', {}, checkout)
    await flushPromises()
    expect(wrapper.emitted('closed')).toContainEqual([4])
    expect(wrapper.text()).not.toContain('no longer open')
    expect(toastError).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('reports a comment that did not save while the page is open, and stays quiet once it is left', async () => {
    api.GetPRFiles.mockResolvedValue([{ filename: 'a.go', status: 'modified', additions: 1, deletions: 0, viewed: false }])
    api.GetFileDiff.mockResolvedValue({ hunks: [] })
    const wrapper = mountView('', {}, checkout)
    await flushPromises()
    const first = await addDraft(wrapper)
    first.fail()
    expect(await first.saved).toBe(false)
    expect(toastError).toHaveBeenCalledOnce()

    const second = await addDraft(wrapper)
    wrapper.unmount()
    second.fail()
    expect(await second.saved).toBe(false)
    expect(toastError).toHaveBeenCalledOnce()
  })
})

describe('DiffReviewView file list', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    localStorage.clear()
    api.SyncPendingReview.mockResolvedValue(pending())
    api.GetPRFiles.mockResolvedValue([])
    api.GetViewedFiles.mockResolvedValue({ files: [] })
  })

  function mountWith(toolbarTarget?: string) {
    return mount(DiffReviewView, {
      props: { threads: [], showThreads: true, isOwnPr: false, headSha: '', active: true, unsentComments: reactive(new Map()) as UnsentComments, toolbarTarget },
      global: { provide: { [REVIEW_TARGET]: () => pr }, stubs: { DiffFileSidebar: true, DiffFileView: FileViewStub } },
      attachTo: document.body,
    })
  }

  it('starts hidden in a guided stop and keeps its own setting apart from the Files view', async () => {
    const bar = document.body.appendChild(Object.assign(document.createElement('div'), { id: 'guide-bar' }))
    const guided = mountWith('#guide-bar')
    await flushPromises()
    expect(guided.findComponent(DiffFileSidebar).exists()).toBe(false)

    bar.querySelector<HTMLButtonElement>('button[aria-label="File list"]')?.click()
    await flushPromises()
    expect(guided.findComponent(DiffFileSidebar).exists()).toBe(true)
    guided.unmount()
    bar.remove()

    localStorage.setItem('gitura.diffFileList', 'false')
    const files = mountWith()
    await flushPromises()
    expect(files.findComponent(DiffFileSidebar).exists()).toBe(false)
    expect(localStorage.getItem('gitura.guideFileList')).toBe('true')
    files.unmount()
  })

  it('shows the file list in the Files view by default', async () => {
    const wrapper = mountWith()
    await flushPromises()
    expect(wrapper.findComponent(DiffFileSidebar).exists()).toBe(true)
    wrapper.unmount()
  })
})
