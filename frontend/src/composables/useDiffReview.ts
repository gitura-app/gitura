import { ref, computed } from 'vue'
import { isTestFile } from '@/lib/diff/testFiles'
import { AddDraftComment, DeleteDraftComment, DiscardPendingReview, GetFileDiff, GetPRFiles, GetViewedFiles, PostImmediateComment, SetFileViewed, SubmitReview, SyncPendingReview, UpdateDraftComment } from '@/api/pr'
import type * as model from '@/types/model'
import { errorMessage } from '@/lib/utils'
import { toast } from 'vue-sonner'
import { toggleRef } from '@/composables/useToggles'
import { submodulesLast } from '@/lib/diff/submodules'
import { fileKey, isPointer, keyOf, repoOf } from '@/lib/diff/fileTree'
import { draftIdentity } from '@/lib/agents/guide'

/**
 * useDiffReview provides reactive state and actions for the diff review view.
 * Manages file list, current file selection, diff loading and pending review state.
 * `local` is set when reviewing a local working tree instead of a pull request.
 */
export function useDiffReview(local = false) {
  const files = ref<model.PRFileDTO[]>([])
  const filesLoading = ref(false)
  const filesError = ref('')
  /** Set when GitHub's viewed state could not be read; every file then shows as not viewed. */
  const viewedError = ref('')

  /** The open file's `fileKey`. */
  const currentFileKey = ref<string | null>(null)
  /** The file `currentDiff` belongs to; trails `currentFileKey` while the next diff loads. */
  const shownFileKey = ref<string | null>(null)
  const currentDiff = ref<model.ParsedDiffDTO | null>(null)
  const diffLoading = ref(false)
  const diffError = ref('')

  const pendingReview = ref<model.PendingReviewDTO | null>(null)

  const hideViewed = toggleRef('hide_viewed')
  const hideTests = toggleRef('hide_tests')
  /** While test files are hidden, mark them viewed whenever the files load. */
  const autoViewTests = toggleRef('auto_view_tests')

  // ── Derived ────────────────────────────────────────────────────────────────

  const currentFile = computed<model.PRFileDTO | null>(
    () => files.value.find((f) => fileKey(f) === currentFileKey.value) ?? null,
  )
  const shownFile = computed<model.PRFileDTO | null>(
    () => files.value.find((f) => fileKey(f) === shownFileKey.value) ?? null,
  )

  const isHidden = (f: model.PRFileDTO) => (hideViewed.value && f.viewed) || (hideTests.value && isTestFile(f.filename))
  const visibleFiles = computed(() => files.value.filter((f) => !isHidden(f)))

  /** Files left to review; test files count only while shown, and nothing counts while viewed state is unknown. */
  const unviewedCount = computed(() =>
    viewedError.value ? 0 : files.value.filter((f) => !f.viewed && !(hideTests.value && isTestFile(f.filename))).length,
  )

  /** Where reviewing picks up: the first shown file not yet viewed, else the first shown file. */
  const startFile = computed(() => visibleFiles.value.find((f) => !f.viewed) ?? visibleFiles.value[0] ?? files.value[0] ?? null)

  /** Position in the full PR file list, so it stays put when filters hide files around it. */
  const currentFileIndex = computed<number>(
    () => files.value.findIndex((f) => fileKey(f) === currentFileKey.value),
  )

  // Moves skip hidden files but start from the open file even when it is hidden itself
  // (e.g. just marked viewed while viewed files are hidden).
  const nextVisible = computed(() => files.value.find((f, i) => i > currentFileIndex.value && !isHidden(f)) ?? null)
  const prevVisible = computed(() => {
    for (let i = currentFileIndex.value - 1; i >= 0; i--) {
      if (!isHidden(files.value[i])) return files.value[i]
    }
    return null
  })

  const canGoPrev = computed(() => prevVisible.value !== null)
  const canGoNext = computed(() => nextVisible.value !== null)

  // ── Actions ────────────────────────────────────────────────────────────────

  /** An earlier error stays until this load answers, so a retry does not blank the message first. */
  async function loadFiles(): Promise<void> {
    filesLoading.value = true
    try {
      const pending = new Map(files.value.filter((f) => viewedSaving.value.has(fileKey(f))).map((f) => [fileKey(f), f.viewed]))
      files.value = submodulesLast(await GetPRFiles()).map((f) => {
        const viewed = pending.get(fileKey(f))
        return viewed === undefined ? f : { ...f, viewed }
      })
      filesError.value = ''
      await loadViewed()
      if (startFile.value && currentFileKey.value === null) {
        await selectFile(fileKey(startFile.value))
      }
    } catch (err) {
      filesError.value = errorMessage(err)
      // The error screen only shows when there are no files, so a failed refresh needs its own notice.
      if (files.value.length) toast.error('Could not refresh files: ' + filesError.value)
    } finally {
      filesLoading.value = false
    }
  }

  async function loadViewed(): Promise<void> {
    try {
      const result = await GetViewedFiles()
      const viewed = new Set(result.files.map((k) => keyOf(k.submodule ?? '', k.path, !!k.pointer)))
      const unknown = new Set(result.unknown_submodules)
      for (const f of files.value) {
        // A save still in flight is newer than what GitHub just reported.
        if (!viewedSaving.value.has(fileKey(f))) f.viewed = viewed.has(fileKey(f))
        if (isPointer(f)) f.submodule_viewed_unknown = unknown.has(f.filename)
      }
      viewedError.value = ''
    } catch (err) {
      viewedError.value = errorMessage(err)
    }
  }

  let diffRequest = 0

  /**
   * The diff on screen (or the error) stays until the next one answers, so files swap without a blank in between.
   * `key` is the file's `fileKey`; `keep` refetches the open file's diff without marking it loading, so its view and scroll stay.
   */
  async function selectFile(key: string, keep = false): Promise<void> {
    const request = ++diffRequest
    currentFileKey.value = key
    if (!keep) diffLoading.value = true
    try {
      const file = files.value.find((f) => fileKey(f) === key)
      if (!file) throw new Error('This file is no longer changed')
      const diff = await GetFileDiff(repoOf(file), file.filename, isPointer(file))
      if (request !== diffRequest) return
      const listed = files.value.find((f) => fileKey(f) === key && f.lines_unknown)
      if (listed) {
        Object.assign(listed, { additions: diff.total_additions, deletions: diff.total_deletions, changes: diff.total_additions + diff.total_deletions, is_binary: diff.is_binary, lines_unknown: false })
      }
      currentDiff.value = diff
      shownFileKey.value = key
      diffError.value = ''
    } catch (err) {
      if (request === diffRequest) diffError.value = errorMessage(err)
    } finally {
      if (request === diffRequest) diffLoading.value = false
    }
  }

  async function nextFile(): Promise<void> {
    if (nextVisible.value) await selectFile(fileKey(nextVisible.value))
  }

  async function prevFile(): Promise<void> {
    if (prevVisible.value) await selectFile(fileKey(prevVisible.value))
  }

  /** `fileKey`s of the files whose viewed state is being saved; their checkbox stays locked until GitHub answers. */
  const viewedSaving = ref(new Set<string>())

  async function setViewed(key: string, viewed: boolean): Promise<void> {
    await setViewedMany([key], viewed)
  }

  /** Marks the files with these `fileKey`s at once; on a failure the files not yet saved roll back and the error is thrown. */
  async function setViewedMany(keys: string[], viewed: boolean): Promise<void> {
    const todo = files.value.filter((f) => keys.includes(fileKey(f)) && f.viewed !== viewed && !viewedSaving.value.has(fileKey(f)))
    if (!todo.length) return
    for (const f of todo) f.viewed = viewed
    const saving = todo.map(fileKey)
    viewedSaving.value = new Set([...viewedSaving.value, ...saving])
    // GitHub keeps one mark per path, so a pointer row and the file replacing it may share it.
    const twinned = !local && todo.some((f) => files.value.some((g) => g !== f && repoOf(g) === repoOf(f) && g.filename === f.filename))
    let i = 0
    let rerouted = false
    try {
      // One at a time: the backend's viewed map is not safe for concurrent writes.
      for (; i < todo.length; i++) if (await SetFileViewed(repoOf(todo[i]), todo[i].filename, isPointer(todo[i]), viewed)) rerouted = true
    } catch (err) {
      // Look the files up again: a refresh meanwhile replaces the file objects.
      const unsaved = new Set(saving.slice(i))
      for (const f of files.value) if (unsaved.has(fileKey(f))) f.viewed = !viewed
      throw err
    } finally {
      const next = new Set(viewedSaving.value)
      for (const key of saving) next.delete(key)
      viewedSaving.value = next
      // The submodule's PR no longer takes Viewed marks: its header and rows read differently now.
      if (rerouted) void loadFiles()
      else if (twinned) void loadViewed()
    }
  }

  // Draft writes still on their way: a switch to another change waits for them before counting what it would drop.
  const draftWrites = new Set<Promise<unknown>>()
  let draftTail: Promise<unknown> = Promise.resolve()
  // One at a time: each returns the whole pending review, and concurrent ones could answer out of the order they applied in.
  function draftWrite(call: () => Promise<model.PendingReviewDTO>): Promise<void> {
    const write = draftTail.then(call).then((r) => void (pendingReview.value = r))
    draftTail = write.catch(() => {})
    draftWrites.add(write)
    void draftTail.finally(() => draftWrites.delete(write))
    return write
  }
  /** Settles once no draft add, edit or delete is on its way, including ones issued while it waits. */
  async function draftsSettled(): Promise<void> {
    while (draftWrites.size) await Promise.allSettled(draftWrites)
  }

  async function addDraftComment(comment: model.DraftCommentDTO): Promise<void> {
    try {
      await draftWrite(() => AddDraftComment(comment))
    } catch (err) {
      throw new Error(errorMessage(err))
    }
  }

  async function postImmediateComment(comment: model.DraftCommentDTO): Promise<model.ReviewCommentDTO> {
    return PostImmediateComment(comment)
  }

  async function submitReview(req: model.ReviewSubmitRequest): Promise<model.ReviewSubmitResult> {
    const result = await SubmitReview(req)
    pendingReview.value = null
    return result
  }

  const draftIndex = (draft: model.DraftCommentDTO) => pendingReview.value?.comments?.indexOf(draft) ?? -1

  // Equal drafts (two identical replies in one thread) are told apart by their order among themselves.
  const sameAs = (identity: string) => (pendingReview.value?.comments ?? []).flatMap((c, i) => (draftIdentity(c) === identity ? [i] : []))

  // Looked up when the write runs: an earlier queued write may have removed a draft before it, shifting the rest.
  function draftAt(identity: string, nth: number): number {
    const i = sameAs(identity)[nth]
    if (i === undefined) throw new Error('conflict: pending comment changed; reload and try again')
    return i
  }

  async function updateDraftComment(draft: model.DraftCommentDTO, base: string, next: string): Promise<void> {
    const id = draftIdentity(draft)
    const nth = Math.max(0, sameAs(id).indexOf(draftIndex(draft)))
    await draftWrite(() => UpdateDraftComment(draftAt(id, nth), base, next))
  }

  async function deleteDraftComment(draft: model.DraftCommentDTO): Promise<void> {
    const id = draftIdentity(draft)
    const nth = Math.max(0, sameAs(id).indexOf(draftIndex(draft)))
    await draftWrite(() => DeleteDraftComment(draftAt(id, nth), draft.body))
  }

  async function discardPendingReview(): Promise<void> {
    await DiscardPendingReview()
    pendingReview.value = null
  }

  /** Reloads the pending review; false when the sync failed and it was cleared instead. */
  async function loadPendingReview(): Promise<boolean> {
    try {
      pendingReview.value = await SyncPendingReview()
      return true
    } catch (err) {
      pendingReview.value = null
      const message = errorMessage(err)
      if (message.includes('conflict:')) toast.error('Could not load the pending review: ' + message)
      return false
    }
  }

  return {
    // state
    files,
    visibleFiles,
    startFile,
    unviewedCount,
    viewedError,
    loadViewed,
    hideViewed,
    hideTests,
    filesLoading,
    filesError,
    currentFileKey,
    currentFile,
    shownFile,
    currentDiff,
    diffLoading,
    diffError,
    pendingReview,
    // derived
    currentFileIndex,
    canGoPrev,
    canGoNext,
    // actions
    loadFiles,
    selectFile,
    nextFile,
    prevFile,
    setViewed,
    setViewedMany,
    viewedSaving,
    autoViewTests,
    addDraftComment,
    postImmediateComment,
    submitReview,
    discardPendingReview,
    loadPendingReview,
    draftIndex,
    updateDraftComment,
    deleteDraftComment,
    draftsSettled,
  }
}

export type DiffReview = ReturnType<typeof useDiffReview>
