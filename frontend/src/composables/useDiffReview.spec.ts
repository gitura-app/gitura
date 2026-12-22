import { describe, it, expect, vi, beforeEach } from 'vite-plus/test'
import type * as model from '@/types/model'
import * as App from '@/api/pr'
import { fileKey } from '@/lib/diff/fileTree'
import { flushPromises } from '@vue/test-utils'

const SetFileViewed = vi.fn()
const AddDraftComment = vi.fn()
const DeleteDraftComment = vi.fn()
const UpdateDraftComment = vi.fn()
const SyncPendingReview = vi.fn()
vi.mock('@/api/pr', () => ({
  SetFileViewed: (...a: unknown[]) => SetFileViewed(...a),
  AddDraftComment: (...a: unknown[]) => AddDraftComment(...a),
  DeleteDraftComment: (...a: unknown[]) => DeleteDraftComment(...a),
  UpdateDraftComment: (...a: unknown[]) => UpdateDraftComment(...a),
  SyncPendingReview: (...a: unknown[]) => SyncPendingReview(...a),
  GetFileDiff: vi.fn().mockResolvedValue({}),
  GetPRFiles: vi.fn(),
  GetViewedFiles: vi.fn(),
  SubmitReview: vi.fn(),
  PostImmediateComment: vi.fn(),
}))
vi.mock('@/api/preferences', () => ({
  GetToggles: vi.fn().mockResolvedValue({}),
  SetToggles: vi.fn().mockResolvedValue(undefined),
}))

const pr = { owner: 'o', repo: 'r', number: 1 }
const checkout = { local: 3, path: '/repo' }
const prFile = (f: Partial<model.PRFileDTO>): model.PRFileDTO => ({
  filename: '', status: '', additions: 0, deletions: 0, changes: 0, is_binary: false, viewed: false, ...f,
})
const parsedDiff = (d: Partial<model.ParsedDiffDTO>): model.ParsedDiffDTO => ({
  filename: '', status: '', is_binary: false, total_additions: 0, total_deletions: 0, hunks: [], ...d,
})
const draft = (d: Partial<model.DraftCommentDTO>): model.DraftCommentDTO => ({ path: '', body: '', line: 0, side: '', ...d })
const viewedFiles = (v: { files: Partial<model.FileKeyDTO>[]; unknown_submodules?: string[] }): model.ViewedFilesDTO => ({
  ...v, files: v.files.map((f) => ({ path: '', ...f })),
})
const pending = (p: { comments: Partial<model.DraftCommentDTO>[] }): model.PendingReviewDTO => ({
  review_id: 0, has_pending: false, head_sha: '', comments: p.comments.map(draft),
})

const { useDiffReview } = await import('./useDiffReview')
const { loadToggles } = await import('./useToggles')

const diffNamed = (filename: string) => parsedDiff({ filename, hunks: [] })

function withFile() {
  const review = useDiffReview(() => pr)
  review.files.value = [prFile({ filename: 'a.go', viewed: false })]
  return review
}

describe('useDiffReview.setViewed', () => {
  beforeEach(() => SetFileViewed.mockReset())

  it('marks the file viewed on GitHub', async () => {
    SetFileViewed.mockResolvedValueOnce(undefined)
    const review = withFile()
    await review.setViewed('a.go', true)
    expect(SetFileViewed).toHaveBeenCalledWith(pr, '', 'a.go', false, true)
    expect(review.files.value[0].viewed).toBe(true)
  })

  it('reloads the files when a submodule PR no longer takes the mark, so the row shows it kept in gitura', async () => {
    SetFileViewed.mockResolvedValueOnce(true)
    vi.mocked(App.GetPRFiles).mockResolvedValueOnce([prFile({ filename: 'lib/a.txt', repo: 'lib', submodule: 'lib', viewed_local: true })])
    vi.mocked(App.GetViewedFiles).mockResolvedValueOnce(viewedFiles({ files: [{ submodule: 'lib', path: 'lib/a.txt' }] }))
    const review = useDiffReview(() => pr)
    review.files.value = [prFile({ filename: 'lib/a.txt', repo: 'lib', submodule: 'lib', viewed: false })]
    await review.setViewed(fileKey(review.files.value[0]), true)
    await vi.waitFor(() => expect(review.files.value[0].viewed_local).toBe(true))
    expect(review.files.value[0].viewed).toBe(true)
  })

  it('ignores another toggle of the same file until GitHub answers', async () => {
    let finish!: () => void
    SetFileViewed.mockImplementationOnce(() => new Promise<void>((r) => { finish = r }))
    const review = withFile()
    const first = review.setViewed('a.go', true)
    expect(review.viewedSaving.value.has('a.go')).toBe(true)
    await review.setViewed('a.go', false)
    expect(SetFileViewed).toHaveBeenCalledTimes(1)
    finish()
    await first
    expect(review.viewedSaving.value.has('a.go')).toBe(false)
    expect(review.files.value[0].viewed).toBe(true)
  })

  it('rolls back when GitHub rejects it', async () => {
    SetFileViewed.mockRejectedValueOnce(new Error('403'))
    const review = withFile()
    await expect(review.setViewed('a.go', true)).rejects.toThrow('403')
    expect(review.files.value[0].viewed).toBe(false)
  })
})

describe('useDiffReview.setViewedMany', () => {
  beforeEach(() => SetFileViewed.mockReset())

  it('saves one file at a time, skips files already in that state, and rolls back the unsaved rest on failure', async () => {
    const review = useDiffReview(() => pr)
    review.files.value = ['a.go', 'b.go', 'c.go', 'd.go'].map((filename) => prFile({ filename, viewed: filename === 'b.go' }))
    let inFlight = 0
    SetFileViewed.mockImplementation(async (_target: unknown, _repo: string, path: string) => {
      expect(++inFlight).toBe(1)
      await Promise.resolve()
      inFlight--
      if (path === 'c.go') throw new Error('403')
    })
    await expect(review.setViewedMany(['a.go', 'b.go', 'c.go', 'd.go'], true)).rejects.toThrow('403')
    expect(SetFileViewed.mock.calls.map((c) => c[2])).toEqual(['a.go', 'c.go'])
    expect(review.files.value.map((f) => f.viewed)).toEqual([true, true, false, false])
    expect(review.viewedSaving.value.size).toBe(0)
  })
})

describe('useDiffReview file filters', () => {
  it('counts unviewed files, leaving out test files only while they are hidden', async () => {
    await loadToggles()
    const review = useDiffReview(() => pr)
    review.files.value = [
      prFile({ filename: 'a.go', viewed: false }),
      prFile({ filename: 'a_test.go', viewed: false }),
      prFile({ filename: 'b.go', viewed: true }),
    ]
    expect(review.unviewedCount.value).toBe(2)
    review.hideTests.value = true
    expect(review.unviewedCount.value).toBe(1)
    review.viewedError.value = 'rate limited'
    expect(review.unviewedCount.value).toBe(0)
  })

  it('moves between shown files from wherever the open file sits, numbering against all files', async () => {
    await loadToggles()
    const review = useDiffReview(() => pr)
    review.files.value = ['a.go', 'a_test.go', 'b.go', 'c.go', 'd.go'].map(
      (filename) => prFile({ filename, viewed: filename === 'b.go' }),
    )
    review.hideTests.value = true
    review.hideViewed.value = true
    await review.selectFile('a.go')
    expect(review.visibleFiles.value.map((f) => f.filename)).toEqual(['a.go', 'c.go', 'd.go'])

    await review.nextFile()
    expect(review.currentFileKey.value).toBe('c.go')
    expect(review.currentFileIndex.value).toBe(3)

    // The open file gets marked viewed: it leaves the list, but moving still works both ways.
    review.files.value[3].viewed = true
    expect(review.visibleFiles.value.map((f) => f.filename)).toEqual(['a.go', 'd.go'])
    expect(review.canGoPrev.value).toBe(true)
    await review.nextFile()
    expect(review.currentFileKey.value).toBe('d.go')
    await review.prevFile()
    expect(review.currentFileKey.value).toBe('a.go')
  })

  it('keeps only the latest diff when files are switched quickly', async () => {
    let resolveSlow!: (v: model.ParsedDiffDTO) => void
    vi.mocked(App.GetFileDiff).mockImplementationOnce(() => new Promise((r) => { resolveSlow = r }))
    vi.mocked(App.GetFileDiff).mockResolvedValueOnce(diffNamed('fast'))
    const review = useDiffReview(() => pr)
    review.files.value = ['a.go', 'b.go'].map((filename) => prFile({ filename }))
    const slow = review.selectFile('a.go')
    await review.selectFile('b.go')
    resolveSlow(diffNamed('slow'))
    await slow
    expect(review.currentFileKey.value).toBe('b.go')
    expect(review.currentDiff.value?.filename).toBe('fast')
  })
})

describe('useDiffReview lines unknown', () => {
  it('fills in the counts and binary flag of a file whose lines were unknown once its diff loads', async () => {
    vi.mocked(App.GetFileDiff).mockResolvedValueOnce(parsedDiff({ filename: 'lib/a.png', is_binary: true, total_additions: 0, total_deletions: 0 }))
    vi.mocked(App.GetFileDiff).mockResolvedValueOnce(parsedDiff({ filename: 'lib/b.c', total_additions: 7, total_deletions: 2 }))
    const review = useDiffReview(() => pr)
    review.files.value = ['lib/a.png', 'lib/b.c'].map((filename) => prFile({ filename, lines_unknown: true }))
    await review.selectFile('lib/a.png')
    await review.selectFile('lib/b.c')
    expect(review.files.value.map(({ is_binary, additions, deletions, lines_unknown }) => ({ is_binary, additions, deletions, lines_unknown }))).toEqual([
      { is_binary: true, additions: 0, deletions: 0, lines_unknown: false },
      { is_binary: false, additions: 7, deletions: 2, lines_unknown: false },
    ])
  })
})

describe('useDiffReview refetch', () => {
  it('keeps the open diff on screen while it is fetched again', async () => {
    vi.mocked(App.GetFileDiff).mockResolvedValueOnce(diffNamed('old'))
    const review = useDiffReview(() => pr)
    review.files.value = [prFile({ filename: 'a.go' })]
    await review.selectFile('a.go')
    let resolve!: (v: model.ParsedDiffDTO) => void
    vi.mocked(App.GetFileDiff).mockImplementationOnce(() => new Promise((r) => { resolve = r }))
    const refetch = review.selectFile('a.go', true)
    expect(review.diffLoading.value).toBe(false)
    expect(review.currentDiff.value?.filename).toBe('old')
    resolve(diffNamed('new'))
    await refetch
    expect(review.currentDiff.value?.filename).toBe('new')
  })
})

describe('useDiffReview start file', () => {
  it('opens the first shown file that has not been viewed yet', async () => {
    await loadToggles()
    vi.mocked(App.GetPRFiles).mockResolvedValueOnce(['a.go', 'b_test.go', 'c.go', 'd.go'].map((filename) => prFile({ filename, viewed: false })))
    vi.mocked(App.GetViewedFiles).mockResolvedValueOnce(viewedFiles({ files: [{ path: 'a.go' }] }))
    const review = useDiffReview(() => pr)
    review.hideTests.value = true
    await review.loadFiles()
    expect(review.currentFileKey.value).toBe('c.go')
  })
})

describe('useDiffReview files sharing a path', () => {
  it('selects, marks viewed and reads the viewed state of a main-repository file and a submodule file at one path apart', async () => {
    SetFileViewed.mockReset().mockResolvedValue(undefined)
    const review = useDiffReview(() => pr)
    review.files.value = [
      prFile({ filename: 'lib/a.txt', status: 'removed', viewed: false }),
      prFile({ filename: 'lib', status: 'submodule', submodule: 'lib', viewed: false }),
      prFile({ filename: 'lib/a.txt', status: 'added', repo: 'lib', submodule: 'lib', viewed: false }),
    ]
    const [own, , inner] = review.files.value

    await review.selectFile(fileKey(inner))
    expect(App.GetFileDiff).toHaveBeenLastCalledWith(pr, 'lib', 'lib/a.txt', false)
    expect(review.currentFile.value).toBe(inner)
    expect(review.currentFileIndex.value).toBe(2)

    await review.setViewed(fileKey(inner), true)
    expect(SetFileViewed).toHaveBeenCalledWith(pr, 'lib', 'lib/a.txt', false, true)
    expect([own.viewed, inner.viewed]).toEqual([false, true])

    vi.mocked(App.GetViewedFiles).mockResolvedValueOnce(viewedFiles({ files: [{ path: 'lib/a.txt' }] }))
    await review.loadViewed()
    expect([own.viewed, inner.viewed]).toEqual([true, false])

    await review.selectFile(fileKey(own))
    expect(App.GetFileDiff).toHaveBeenLastCalledWith(pr, '', 'lib/a.txt', false)
    expect(review.currentFile.value).toBe(own)
  })
})

describe('useDiffReview submodule replaced by a file at its path', () => {
  it('selects, marks viewed and reads the viewed state of the pointer row and the file apart', async () => {
    SetFileViewed.mockReset().mockResolvedValue(undefined)
    vi.mocked(App.GetViewedFiles).mockResolvedValue(viewedFiles({ files: [{ path: 'lib', pointer: true }] }))
    const review = useDiffReview(() => pr)
    review.files.value = [
      prFile({ filename: 'lib', status: 'submodule', submodule: 'lib', viewed: false }),
      prFile({ filename: 'lib', status: 'added', viewed: false }),
    ]
    const [pointer, file] = review.files.value
    expect(fileKey(pointer)).not.toBe(fileKey(file))

    await review.selectFile(fileKey(file))
    expect(App.GetFileDiff).toHaveBeenLastCalledWith(pr, '', 'lib', false)
    expect(review.currentFile.value).toBe(file)
    await review.selectFile(fileKey(pointer))
    expect(App.GetFileDiff).toHaveBeenLastCalledWith(pr, '', 'lib', true)
    expect(review.currentFile.value).toBe(pointer)

    await review.setViewed(fileKey(pointer), true)
    expect(SetFileViewed).toHaveBeenCalledWith(pr, '', 'lib', true, true)
    await flushPromises()
    expect(App.GetViewedFiles).toHaveBeenCalled()
    expect([pointer.viewed, file.viewed]).toEqual([true, false])
    vi.mocked(App.GetViewedFiles).mockReset()
  })

  it('skips reading the marks again in a local review, which keeps one per row', async () => {
    SetFileViewed.mockReset().mockResolvedValue(false)
    vi.mocked(App.GetViewedFiles).mockReset()
    const review = useDiffReview(() => checkout)
    review.files.value = [
      prFile({ filename: 'lib', status: 'submodule', submodule: 'lib', viewed: false }),
      prFile({ filename: 'lib', status: 'added', viewed: false }),
    ]
    await review.setViewed(fileKey(review.files.value[0]), true)
    await flushPromises()
    expect(SetFileViewed).toHaveBeenCalledWith(checkout, '', 'lib', true, true)
    expect(App.GetViewedFiles).not.toHaveBeenCalled()
  })
})

describe('useDiffReview submodule Viewed marks', () => {
  it('flags the submodule whose PR marks could not be read on the load that lists it', async () => {
    const pointer = { filename: 'lib', status: 'submodule', submodule: 'lib', submodule_pr: 'o/lib#3', viewed: false }
    vi.mocked(App.GetPRFiles).mockResolvedValueOnce([prFile(pointer), prFile({ filename: 'lib/a.txt', repo: 'lib', submodule: 'lib', viewed: false })])
    vi.mocked(App.GetViewedFiles).mockResolvedValueOnce(viewedFiles({ files: [], unknown_submodules: ['lib'] }))
    const review = useDiffReview(() => pr)
    await review.loadFiles()
    expect(review.files.value.find((f) => f.filename === 'lib')?.submodule_viewed_unknown).toBe(true)

    vi.mocked(App.GetViewedFiles).mockResolvedValueOnce(viewedFiles({ files: [] }))
    await review.loadViewed()
    expect(review.files.value.find((f) => f.filename === 'lib')?.submodule_viewed_unknown).toBe(false)
  })
})

describe('useDiffReview.draftsSettled', () => {
  it('waits for a draft write started while it waits', async () => {
    const done: (() => void)[] = []
    AddDraftComment.mockImplementation(() => new Promise<void>((resolve) => done.push(resolve)))
    const review = useDiffReview(() => pr)
    const first = review.addDraftComment(draft({ path: 'a.go', body: 'one' }))
    let settled = false
    void review.draftsSettled().then(() => (settled = true))
    const second = review.addDraftComment(draft({ path: 'b.go', body: 'two' }))
    await flushPromises()
    done[0]()
    await first
    await flushPromises()
    expect(settled).toBe(false)
    done[1]()
    await second
    await flushPromises()
    expect(settled).toBe(true)
  })

  it('sends draft writes one at a time, so the last pending review shown is the last one written', async () => {
    const done: ((r: model.PendingReviewDTO) => void)[] = []
    AddDraftComment.mockReset()
    AddDraftComment.mockImplementation(() => new Promise((resolve) => done.push(resolve)))
    const review = useDiffReview(() => pr)
    const first = review.addDraftComment(draft({ path: 'a.go', body: 'one' }))
    const second = review.addDraftComment(draft({ path: 'b.go', body: 'two' }))
    await flushPromises()
    expect(AddDraftComment).toHaveBeenCalledTimes(1)
    done[0](pending({ comments: [{ path: 'a.go', body: 'one' }] }))
    await first
    await flushPromises()
    expect(AddDraftComment).toHaveBeenCalledTimes(2)
    done[1](pending({ comments: [{ path: 'a.go', body: 'one' }, { path: 'b.go', body: 'two' }] }))
    await second
    expect(review.pendingReview.value?.comments).toHaveLength(2)
  })

  it('edits the reply it was asked to among identical ones, after a queued delete of an earlier one', async () => {
    const reply = (id: number) => ({ id, path: 'a.go', line: 0, side: 'RIGHT', body: 'same', thread_id: 'T1' })
    const deleted: ((r: model.PendingReviewDTO) => void)[] = []
    DeleteDraftComment.mockImplementation(() => new Promise((resolve) => deleted.push(resolve)))
    UpdateDraftComment.mockResolvedValue(pending({ comments: [reply(2), reply(3)] }))
    const review = useDiffReview(() => pr)
    review.pendingReview.value = pending({ comments: [reply(1), reply(2), reply(3)] })
    const [first, second] = review.pendingReview.value.comments ?? []
    const removing = review.deleteDraftComment(first)
    const editing = review.updateDraftComment(second, 'same', 'changed')
    await flushPromises()
    expect(DeleteDraftComment).toHaveBeenLastCalledWith(pr, 0, 'same')
    deleted[0](pending({ comments: [reply(2), reply(3)] }))
    await removing
    await editing
    expect(UpdateDraftComment).toHaveBeenLastCalledWith(pr, 0, 'same', 'changed')
  })

  it('loads the pending review GitHub changed when deleting its last draft kept it', async () => {
    const kept = 'conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, so it was kept'
    DeleteDraftComment.mockRejectedValueOnce(new Error(kept))
    SyncPendingReview.mockResolvedValueOnce(pending({ comments: [{ id: 2, path: 'a.go', line: 4, side: 'RIGHT', body: 'added by an agent' }] }))
    const review = useDiffReview(() => pr)
    review.pendingReview.value = pending({ comments: [{ id: 1, path: 'a.go', line: 3, side: 'RIGHT', body: 'only' }] })
    const [only] = review.pendingReview.value.comments ?? []
    await expect(review.deleteDraftComment(only)).rejects.toThrow(kept)
    expect(review.pendingReview.value?.comments?.map((c) => c.body)).toEqual(['added by an agent'])
  })

  it('stays unsettled and holds the next write until the changed pending review has loaded', async () => {
    const kept = 'conflict: your pending review changed on GitHub since gitura loaded it; the changes are loaded here, so it was kept'
    DeleteDraftComment.mockReset()
    DeleteDraftComment.mockRejectedValueOnce(new Error(kept))
    AddDraftComment.mockReset()
    AddDraftComment.mockResolvedValue(pending({ comments: [] }))
    let loaded!: (r: model.PendingReviewDTO) => void
    SyncPendingReview.mockImplementationOnce(() => new Promise((resolve) => (loaded = resolve)))
    const review = useDiffReview(() => pr)
    review.pendingReview.value = pending({ comments: [{ id: 1, path: 'a.go', line: 3, side: 'RIGHT', body: 'only' }] })
    const [only] = review.pendingReview.value.comments ?? []
    const removing = review.deleteDraftComment(only).catch((e: Error) => e.message)
    const adding = review.addDraftComment(draft({ path: 'b.go', body: 'next' }))
    let settled = false
    void review.draftsSettled().then(() => (settled = true))
    await flushPromises()
    expect(SyncPendingReview).toHaveBeenCalled()
    expect(settled).toBe(false)
    expect(AddDraftComment).not.toHaveBeenCalled()
    loaded(pending({ comments: [] }))
    expect(await removing).toBe(kept)
    await adding
    await flushPromises()
    expect(AddDraftComment).toHaveBeenCalledTimes(1)
    expect(settled).toBe(true)
  })

  it('finds a queued delete\'s draft when it runs, after earlier writes moved it', async () => {
    const [a, b, c] = [{ id: 1, path: 'a.go', line: 1, body: 'x' }, { id: 2, path: 'b.go', line: 2, body: 'y' }, { id: 3, path: 'c.go', line: 3, body: 'y' }]
    const done: ((r: model.PendingReviewDTO) => void)[] = []
    DeleteDraftComment.mockImplementation(() => new Promise((resolve) => done.push(resolve)))
    const review = useDiffReview(() => pr)
    review.pendingReview.value = pending({ comments: [a, b, c] })
    const [da, db] = review.pendingReview.value.comments ?? []
    const first = review.deleteDraftComment(da)
    const second = review.deleteDraftComment(db)
    await flushPromises()
    done[0](pending({ comments: [b, c] }))
    await first
    await flushPromises()
    expect(DeleteDraftComment).toHaveBeenLastCalledWith(pr, 0, 'y')
    done[1](pending({ comments: [c] }))
    await second
  })
})

describe('useDiffReview targets', () => {
  it('keeps each review on its own target, in every call', async () => {
    const files = vi.mocked(App.GetPRFiles).mockReset().mockResolvedValue([prFile({ filename: 'a.go' })])
    vi.mocked(App.GetViewedFiles).mockReset().mockResolvedValue(viewedFiles({ files: [] }))
    vi.mocked(App.GetFileDiff).mockClear()
    AddDraftComment.mockReset().mockResolvedValue(pending({ comments: [] }))
    const other = { owner: 'o', repo: 'r', number: 2 }
    const targets = [pr, other, checkout]
    const reviews = targets.map((t) => useDiffReview(() => t))
    await Promise.all(reviews.map((r) => r.loadFiles()))
    await Promise.all(reviews.map((r) => r.addDraftComment(draft({ path: 'a.go' }))))
    for (const fn of [files, vi.mocked(App.GetViewedFiles), vi.mocked(App.GetFileDiff), AddDraftComment]) {
      expect(fn.mock.calls.map((c: unknown[]) => c[0])).toEqual([...targets])
    }
  })

  it('refuses to submit or post at once on a local checkout', async () => {
    const review = useDiffReview(() => checkout)
    await expect(review.submitReview({ verdict: 'COMMENT', body: '' })).rejects.toThrow('needs a pull request')
    await expect(review.postImmediateComment(draft({ path: 'a.go' }))).rejects.toThrow('needs a pull request')
  })
})

describe('useDiffReview on a checkout started again', () => {
  const gone = new Error('conflict: this checkout is no longer open')

  it('stops a run of Viewed marks at the session it began on, then reads what the new one has', async () => {
    let session = 1
    let answer!: () => void
    SetFileViewed.mockReset()
      .mockImplementationOnce(() => new Promise<void>((resolve) => (answer = resolve)))
      .mockRejectedValueOnce(gone)
    const viewed = vi.mocked(App.GetViewedFiles).mockReset().mockResolvedValue(viewedFiles({ files: [{ path: 'c.go' }] }))
    const onClosed = vi.fn()
    const review = useDiffReview(() => ({ local: session, path: '/repo' }), onClosed)
    review.files.value = ['a.go', 'b.go', 'c.go'].map((filename) => prFile({ filename }))
    const marking = review.setViewedMany(['a.go', 'b.go', 'c.go'], true)
    session = 2
    answer()
    await marking
    await flushPromises()
    expect(SetFileViewed.mock.calls.map((c) => [c[0].local, c[2]])).toEqual([[1, 'a.go'], [1, 'b.go']])
    expect(onClosed.mock.calls).toEqual([[1]])
    expect(viewed).toHaveBeenCalledExactlyOnceWith({ local: 2, path: '/repo' })
    expect(review.files.value.map((f) => f.viewed)).toEqual([false, false, true])
  })

  it('sends a queued draft write to the session it was made in', async () => {
    let session = 1
    AddDraftComment.mockReset().mockImplementationOnce(async () => { session = 2; return pending({ comments: [] }) }).mockRejectedValueOnce(gone)
    const review = useDiffReview(() => ({ local: session, path: '/repo' }))
    const first = review.addDraftComment(draft({ body: 'one' }))
    const second = review.addDraftComment(draft({ body: 'two' }))
    await first
    await expect(second).rejects.toThrow('no longer open')
    expect(AddDraftComment.mock.calls.map((c) => c[0].local)).toEqual([1, 1])
  })

  it('keeps the drafts on screen when their sync finds the session closed', async () => {
    SyncPendingReview.mockRejectedValueOnce(gone)
    const review = useDiffReview(() => checkout)
    review.pendingReview.value = pending({ comments: [{ body: 'one' }] })
    expect(await review.loadPendingReview()).toBe(false)
    expect(review.pendingReview.value?.comments).toHaveLength(1)
  })
})
