import { computed, onBeforeUnmount, reactive, ref, watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { fileKey, isPointer, repoOf } from '@/lib/diff/fileTree'
import { anchorKey, type CommentTarget, type LineSelection, type Side, type UnsentComments } from '@/lib/diff/diffLayout'
import type * as model from '@/types/model'

/** Line 0 targets the whole file; no hunk matches it, so Shift-clicking a line never extends it. */
export const FILE_TARGET: CommentTarget = { side: 'RIGHT', hunk: -1, line: 0 }

/** What the comment form reads from the file view's props. */
interface CommentFormProps {
  file: model.PRFileDTO
  unsentComments: UnsentComments
  postComment: (comment: model.DraftCommentDTO, mode: 'draft' | 'immediate') => Promise<boolean>
  headSha?: string
  submoduleRange?: string
  showThreads: boolean
}

/**
 * The new-comment form of a file's diff: the lines it targets, picked by click, drag or Shift-click, its text kept
 * per file in `unsentComments`, and posting it. `threadsAt` counts the threads shown at an anchor.
 */
export function useCommentForm(props: CommentFormProps, hunks: Readonly<Ref<model.DiffHunkDTO[]>>, threadsAt: (at: string) => number) {
  const form = ref<CommentTarget | null>(null)
  const fileForm = computed(() => form.value?.line === 0)
  const formDraft = reactive({ body: '' })

  // A comment that is sending stays in the shared map marked `sending`, so every view of the file
  // shows it locked instead of offering it again or letting a competing draft replace it.
  const sending = computed(() => !!props.unsentComments.get(fileKey(props.file))?.sending)
  function stashForm(key: string): void {
    if (props.unsentComments.get(key)?.sending) return
    if (form.value && formDraft.body.trim()) props.unsentComments.set(key, { target: form.value, body: formDraft.body })
    else props.unsentComments.delete(key)
  }
  // Hunks can be dropped (hiding whitespace), shifting indexes; Shift-click must not extend across hunks.
  function inCurrentHunk(f: CommentTarget): CommentTarget {
    if (!f.line) return f
    const hunk = hunks.value.findIndex((h) =>
      (h.lines ?? []).some((l) => (f.side === 'LEFT' ? l.type !== 'add' && l.old_no : l.type !== 'delete' && l.new_no) === f.line),
    )
    return hunk === f.hunk ? f : { ...f, hunk }
  }
  // TODO: a restored comment whose line is gone after new commits stays hidden until the file is left.
  function restoreForm(key: string): void {
    const saved = props.unsentComments.get(key)
    form.value = saved ? inCurrentHunk(saved.target) : null
    formDraft.body = saved?.body ?? ''
  }
  restoreForm(fileKey(props.file))
  onBeforeUnmount(() => stashForm(fileKey(props.file)))
  const drag = ref<{ side: Side; hunk: number; anchor: number; current: number } | null>(null)
  watch(() => fileKey(props.file), (key, previous) => {
    stashForm(previous)
    restoreForm(key)
    drag.value = null
  })
  watch(form, (f) => {
    if (!f) formDraft.body = ''
  })
  watch(hunks, () => {
    if (form.value) form.value = inCurrentHunk(form.value)
  })
  // A send started from an earlier view of this file succeeded: drop the locked copy shown here.
  watch(() => props.unsentComments.get(fileKey(props.file)), (entry, previous) => {
    if (previous?.sending && !entry) form.value = null
  })

  const pinned = () => ({ headSha: props.headSha, range: props.submoduleRange })

  function rangeTarget(side: Side, hunk: number, a: number, b: number): CommentTarget {
    const [lo, hi] = a <= b ? [a, b] : [b, a]
    return { side, hunk, line: hi, startLine: lo !== hi ? lo : undefined }
  }

  /** With Shift, grows the open comment range when the line is on the same side and hunk. */
  function extendForm(side: Side, hunk: number, line: number): boolean {
    const f = form.value
    if (!f || f.side !== side || f.hunk !== hunk) return false
    form.value = { ...rangeTarget(side, hunk, Math.min(f.startLine ?? f.line, line), Math.max(f.line, line)), headSha: f.headSha, range: f.range }
    return true
  }

  function onPress(side: Side, hunk: number, line: number, shift: boolean): void {
    if (sending.value) return
    if (shift && extendForm(side, hunk, line)) return
    drag.value = { side, hunk, anchor: line, current: line }
  }

  function onHover(side: Side, hunk: number, line: number): void {
    if (drag.value && drag.value.side === side && drag.value.hunk === hunk) drag.value.current = line
  }

  function onActivate(side: Side, hunk: number, line: number, shift: boolean): void {
    if (sending.value) return
    if (shift && extendForm(side, hunk, line)) return
    form.value = { side, hunk, line, ...pinned() }
  }

  useEventListener(window, 'mouseup', () => {
    const d = drag.value
    if (!d) return
    drag.value = null
    form.value = { ...rangeTarget(d.side, d.hunk, d.anchor, d.current), ...pinned() }
  })

  const selection = computed<LineSelection | null>(() => {
    const d = drag.value
    if (d) return { side: d.side, from: Math.min(d.anchor, d.current), to: Math.max(d.anchor, d.current) }
    const f = form.value
    return f?.line ? { side: f.side, from: f.startLine ?? f.line, to: f.line } : null
  })

  // The form stays up until the posted comment comes back as a thread (3s at most), so the two swap in one move.
  const unmounted = ref(false)
  onBeforeUnmount(() => (unmounted.value = true))
  function threadLands(at: string): Promise<void> {
    const count = () => threadsAt(at)
    const before = count()
    return new Promise((resolve) => {
      const finish = () => {
        stop()
        clearTimeout(timer)
        resolve()
      }
      const stop = watch(() => unmounted.value || count() > before, (landed) => landed && finish())
      const timer = setTimeout(finish, 3000)
    })
  }

  async function submitComment(body: string, submitMode: 'draft' | 'immediate'): Promise<boolean> {
    const t = form.value
    if (!t || sending.value) return false
    const key = fileKey(props.file)
    const comment = {
      path: props.file.filename,
      submodule: repoOf(props.file),
      pointer: isPointer(props.file),
      head_sha: t.headSha,
      range: t.range,
      body,
      line: t.line,
      side: t.side,
      start_line: t.startLine,
      start_side: t.startLine ? t.side : undefined,
    } as model.DraftCommentDTO
    props.unsentComments.set(key, { target: t, body: formDraft.body, sending: true })
    const entry = props.unsentComments.get(key)
    let ok = false
    try {
      ok = await props.postComment(comment, submitMode)
      // A submodule file's comment goes to its PR or the parent's conversation, never a thread on this diff.
      if (ok && submitMode === 'immediate' && props.showThreads && !props.submoduleRange && !unmounted.value) await threadLands(anchorKey(t.side, t.line))
    } finally {
      if (entry && props.unsentComments.get(key) === entry) {
        if (ok) props.unsentComments.delete(key)
        else entry.sending = false
      }
    }
    if (ok && form.value === t) form.value = null
    return ok
  }

  /** Opens the comment form for the whole file. */
  function commentOnFile(): void {
    if (!sending.value) form.value = { ...FILE_TARGET, ...pinned() }
  }

  return { form, fileForm, formDraft, sending, selection, onPress, onHover, onActivate, submitComment, commentOnFile, stash: () => stashForm(fileKey(props.file)) }
}
