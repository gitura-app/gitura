import { nextTick, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import { confetti } from '@/components/motion/wow'
import { errorMessage } from '@/lib/utils'
import { isTestFile } from '@/lib/diff/testFiles'
import { fileKey } from '@/lib/diff/fileTree'
import type { DiffReview } from '@/composables/useDiffReview'
import type * as model from '@/types/model'

/** The Viewed marks of a diff review: the user's toggles, the files just marked, and test files marked while hidden. */
export function useViewedMarks(review: DiffReview) {
  const { files, setViewedMany, canGoNext, nextFile, hideViewed, hideTests, startFile, autoViewTests, filesLoading, viewedError, shownFile, viewedSaving } = review

  const allViewed = () => files.value.length > 0 && files.value.every((f) => f.viewed)
  const justViewed = ref(new Set<string>())
  let justViewedTimer: ReturnType<typeof setTimeout> | undefined

  /** A save the user asked for, of files by `fileKey`: the files just marked show it off, and the one that completes the review fires confetti once saved. */
  async function saveViewed(keys: string[], viewed: boolean): Promise<void> {
    const wasDone = allViewed()
    const marked = viewed ? files.value.filter((f) => keys.includes(fileKey(f)) && !f.viewed).map(fileKey) : []
    const saving = setViewedMany(keys, viewed)
    if (marked.length && marked.length <= 15) {
      justViewed.value = new Set(marked)
      clearTimeout(justViewedTimer)
      justViewedTimer = setTimeout(() => (justViewed.value = new Set()), 1500)
    }
    await saving
    if (viewed && !wasDone && allViewed()) confetti(document.querySelector('#viewed-toggle:not([inert] *)'))
  }

  // Marking a file viewed moves on to the next shown file, while the save finishes in the background.
  async function toggleViewed(file: model.PRFileDTO, viewed: boolean): Promise<void> {
    const keepFocus = document.activeElement?.id === 'viewed-toggle'
    const saving = saveViewed([fileKey(file)], viewed)
    if (viewed && canGoNext.value) {
      void nextFile().then(async () => {
        if (!keepFocus) return
        await nextTick()
        // The file being left is still fading out, with a checkbox of its own.
        document.querySelector<HTMLElement>('#viewed-toggle:not([inert] *)')?.focus()
      })
    } else if (viewed) {
      const filtered = hideViewed.value || hideTests.value
      toast(startFile.value && !startFile.value.viewed
        ? 'Last file reached; some earlier files are not viewed yet'
        : filtered ? 'All shown files viewed' : 'All files viewed')
    }
    try {
      await saving
    } catch (err) {
      toast.error(`Could not update viewed state for ${file.filename}: ${errorMessage(err)}`)
    }
  }

  async function markViewed(keys: string[], viewed: boolean, byUser = false): Promise<void> {
    try {
      await (byUser ? saveViewed(keys, viewed) : setViewedMany(keys, viewed))
    } catch (err) {
      toast.error(`Could not update viewed state: ${errorMessage(err)}`)
    }
  }

  function toggleShownViewed(): void {
    const file = shownFile.value
    if (file && !viewedSaving.value.has(fileKey(file))) void toggleViewed(file, !file.viewed)
  }

  // Runs once per load (not on every viewed change), so a rejected save is not retried in a loop.
  watch(() => hideTests.value && autoViewTests.value && !filesLoading.value && !viewedError.value && files.value.length > 0, (ready) => {
    if (ready) void markViewed(files.value.filter((f) => isTestFile(f.filename)).map(fileKey), true)
  })

  return { justViewed, toggleViewed, markViewed, toggleShownViewed }
}

export type ViewedMarks = ReturnType<typeof useViewedMarks>
