<script lang="ts">
import { computed, markRaw, reactive, ref, watch, type Ref } from 'vue'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'
import { confetti, reducedMotion } from '@/components/motion/wow'
import ReviewSubmittedNote from './ReviewSubmittedNote.vue'
import type { Verdict } from './VerdictPicker.vue'
import { inFlightReview, keepChoices, submitBlocker, submoduleRequest, type SubmoduleChoice } from './SubmoduleReviewChoices.vue'
import { desktop } from '@/lib/platform/desktop'
import { SubmoduleDrafts } from '@/api/pr'
import { defaultCommandFor, loadDefaultCommands } from '@/composables/useCommands'
import { copyText } from '@/lib/platform/openExternal'
import { formatLocalReview } from '@/lib/pr/localReview'
import { draftIdentity } from '@/lib/agents/guide'
import { isPointer } from '@/lib/diff/fileTree'
import type { DiffReview } from '@/composables/useDiffReview'
import type * as model from '@/types/model'
import type { ReviewTarget } from '@/types/pr'
import { requirePR } from '@/composables/useReviewTarget'
import { runCommands } from '@/composables/useRuns'

/** What a submit tells the view holding the review, which passes each on as its own event. */
export interface ReviewSubmitEvents {
  submitting: (token: symbol) => void
  sent: (token: symbol, drafts: model.DraftCommentDTO[]) => void
  ran: () => void
  threadsChanged: () => void
}

/** The submit, local send and discard dialogs of a diff review, and what sending the pending review does. */
export function useReviewSubmit(review: DiffReview, opts: {
  target: () => ReviewTarget
  /** The head on screen, which a review without comments must still find on the PR. */
  headSha: () => string
  draftsStale: Ref<boolean>
  /** Settles once the first load of the files and pending review has. */
  firstSync: () => Promise<void>
  events: ReviewSubmitEvents
}) {
  const { pendingReview, files, loadFiles, loadPendingReview, submitReview, discardPendingReview, leftBehind } = review
  const { events, target } = opts

  const pendingCount = computed(() => pendingReview.value?.comments?.length ?? 0)
  // An unsettled submit may have left a pending review on GitHub even with no drafts here.
  const canDiscard = computed(() => !!pendingReview.value?.has_pending || !!pendingReview.value?.in_flight_review)

  // A dialog is still fading out while the review empties: it lists a snapshot taken when it opens, and resets on the next open.
  const dialog = reactive({ comments: [] as model.DraftCommentDTO[], staleSha: '' })
  let submitted = false
  let discarded = false
  function snapshotReview(): void {
    dialog.comments = pendingReview.value?.comments ?? []
    dialog.staleSha = opts.draftsStale.value ? pendingReview.value?.head_sha.slice(0, 7) ?? '' : ''
  }

  const submitPanelOpen = ref(false)
  const verdict = ref<Verdict>('COMMENT')
  const reviewBody = ref('')
  const submitLoading = ref(false)
  /** Whether the review is on its way: leaving before it is settled would lose its `sent`. */
  const sending = ref(false)
  const submoduleDrafts = ref<model.SubmoduleDraftsDTO[]>([])
  const submoduleChoices = ref<Record<string, SubmoduleChoice>>({})
  const submoduleDraftsLoading = ref(false)
  const submoduleDraftsError = ref('')
  const discardDialogOpen = ref(false)
  const discardLoading = ref(false)
  watch(() => pendingReview.value?.in_flight_review, (r) => {
    const held = inFlightReview(r)
    if (held) [verdict.value, reviewBody.value] = [held.verdict, held.body]
  }, { immediate: true })

  const submitBlocked = computed(() =>
    submitBlocker(verdict.value, reviewBody.value, pendingReview.value?.comments ?? [], submoduleDrafts.value, submoduleChoices.value),
  )
  const canSubmit = computed(
    () => !submitLoading.value && !submoduleDraftsLoading.value && !submoduleDraftsError.value && !submitBlocked.value,
  )

  async function openSubmitPanel(): Promise<void> {
    if (submitted) {
      submitted = submitLoading.value = false
      reviewBody.value = ''
      verdict.value = 'COMMENT'
      submoduleChoices.value = {}
    }
    snapshotReview()
    submitPanelOpen.value = true
    if ('local' in target()) return
    // Opened before the first sync of the pending review: its drafts, and the choices they need, are still on the way.
    submoduleDraftsLoading.value = true
    await opts.firstSync()
    snapshotReview()
    void loadSubmoduleDrafts()
  }

  let draftsRequest = 0
  /** `retry` looks up again a submodule PR whose lookup failed, without waiting out the backend's backoff. */
  async function loadSubmoduleDrafts(retry = false): Promise<void> {
    const request = ++draftsRequest
    submoduleDrafts.value = []
    submoduleDraftsError.value = ''
    submoduleDraftsLoading.value = !!pendingReview.value?.comments?.some((c) => c.submodule)
    if (!submoduleDraftsLoading.value) return
    try {
      const drafts = await SubmoduleDrafts(requirePR(target()), retry)
      if (request !== draftsRequest) return
      submoduleDrafts.value = drafts
      submoduleChoices.value = keepChoices(drafts, submoduleChoices.value)
      // The backend looked a submodule's PR up again and found otherwise: the file list's routing and Viewed marks are stale.
      const pointers = new Map(files.value.filter(isPointer).map((f) => [f.filename, f]))
      const moved = (d: model.SubmoduleDraftsDTO, p = pointers.get(d.path)) =>
        !!p && ((p.submodule_pr ?? '') !== (d.pr ?? '') || !!p.submodule_pr_unknown !== !!d.pr_unknown)
      if (drafts.some((d) => d.rerouted || moved(d))) void loadFiles()
    } catch (err) {
      if (request === draftsRequest) submoduleDraftsError.value = errorMessage(err)
    } finally {
      if (request === draftsRequest) submoduleDraftsLoading.value = false
    }
  }

  function openDiscardDialog(): void {
    if (discarded) discarded = discardLoading.value = false
    snapshotReview()
    discardDialogOpen.value = true
  }

  /** Where the paper plane takes off from, in window coordinates. */
  const flight = ref<{ x: number; y: number } | null>(null)
  function sendOff(from: DOMRect): void {
    if (!reducedMotion()) flight.value = { x: from.x + from.width / 2, y: from.y + from.height / 2 }
  }

  async function handleSubmitReview(event: MouseEvent): Promise<void> {
    const from = (event.currentTarget as HTMLElement).getBoundingClientRect()
    submitLoading.value = sending.value = true
    const drafts = pendingReview.value?.comments ?? []
    const token = Symbol('review')
    events.submitting(token)
    try {
      const result = await submitReview({
        verdict: verdict.value,
        body: reviewBody.value,
        head_sha: opts.headSha(),
        submodules: submoduleRequest(submoduleDrafts.value, submoduleChoices.value),
      })
      submitted = true
      submitPanelOpen.value = false
      sendOff(from)
      events.sent(token, drafts)
      if (verdict.value === 'APPROVE') confetti()
      const extra = !!result.submodule_review_urls?.length || !!result.submodule_comment_urls?.length || !!result.folded_comments
      toast('Review submitted', extra ? { description: markRaw(ReviewSubmittedNote), componentProps: { result }, duration: 10000 } : {})
      events.threadsChanged()
      void loadFiles()
    } catch (err) {
      // Drafts already posted to a submodule PR before the failure leave the pending review; a submodule PR found
      // closed or moved on no longer takes comments or Viewed marks, which the file list shows too.
      const synced = await loadPendingReview()
      await Promise.all([loadSubmoduleDrafts(), errorMessage(err).includes('conflict:') && loadFiles()])
      snapshotReview()
      // A pending review that changed on GitHub was merged into the drafts on this PR's files, so those it lost
      // there weren't posted; drafts on submodule files can still have been.
      const merged = errorMessage(err).includes('changed on GitHub')
      const left = new Set((pendingReview.value?.comments ?? []).map(draftIdentity))
      const posted = synced ? drafts.filter((d) => !left.has(draftIdentity(d)) && (!merged || !!d.submodule)) : []
      if (posted.length) events.sent(token, posted)
      toast.error('Could not submit the review: ' + errorMessage(err), posted.length ? { description: 'Some comments were already posted and are no longer pending.' } : {})
      submitLoading.value = false
    } finally {
      sending.value = false
    }
  }

  // ── Local review: hand comments to a command or the clipboard ────────────
  const commands = ref<model.CommandDTO[]>([])
  const commandName = ref('')
  const localMarkdown = computed(() => formatLocalReview(pendingReview.value?.comments ?? []))

  async function openLocalPanel(): Promise<void> {
    void openSubmitPanel()
    try {
      commands.value = await (await desktop()).GetCommands()
      await loadDefaultCommands()
      const fallback = defaultCommandFor('review')
      if (!commands.value.some((c) => c.name === commandName.value)) {
        commandName.value = commands.value.some((c) => c.name === fallback) ? fallback : commands.value[0]?.name ?? ''
      }
    } catch (err) {
      toast.error('Could not load commands: ' + errorMessage(err))
    }
  }

  async function copyLocalReview(): Promise<void> {
    try {
      await copyText(localMarkdown.value)
      toast('Comments copied as markdown')
    } catch {
      toast.error('Could not copy to the clipboard')
    }
  }

  /** Clears the comments a command was started on; the command has them, whatever comes of this. */
  async function clearSent(): Promise<void> {
    try {
      await discardPendingReview()
    } catch (err) {
      if (!leftBehind(err)) toast.error('The command has your comments, but gitura couldn’t clear them here: ' + errorMessage(err), { description: 'Discard them yourself so you don’t send them twice.' })
    }
  }

  async function sendLocalReview(event: MouseEvent): Promise<void> {
    const from = (event.currentTarget as HTMLElement).getBoundingClientRect()
    submitLoading.value = sending.value = true
    const drafts = pendingReview.value?.comments ?? []
    const token = Symbol('run')
    events.submitting(token)
    try {
      const runs = await runCommands(target(), [commandName.value], localMarkdown.value)
      // One deleted elsewhere starts nothing, and the comments must stay.
      if (!runs?.length) throw new Error(`${commandName.value} is no longer in Settings`)
      events.sent(token, drafts)
      await clearSent()
      submitted = true
      submitPanelOpen.value = false
      sendOff(from)
      events.ran()
    } catch (err) {
      if (leftBehind(err)) return
      toast.error('Could not run the command: ' + errorMessage(err))
      submitLoading.value = false
    } finally {
      sending.value = false
    }
  }

  async function handleDiscardReview(): Promise<void> {
    discardLoading.value = true
    try {
      await discardPendingReview()
      discarded = true
      discardDialogOpen.value = false
      toast('Review discarded')
    } catch (err) {
      if (leftBehind(err)) return
      toast.error('Could not discard the review: ' + errorMessage(err))
      discardLoading.value = false
    }
  }

  return {
    pendingReview, pendingCount, canDiscard, dialog, submitPanelOpen, verdict, reviewBody, submitLoading, sending,
    submoduleDrafts, submoduleChoices, submoduleDraftsLoading, submoduleDraftsError, submitBlocked, canSubmit,
    discardDialogOpen, discardLoading, flight, commands, commandName,
    openSubmitPanel, openLocalPanel, openDiscardDialog, loadSubmoduleDrafts, handleSubmitReview,
    copyLocalReview, sendLocalReview, handleDiscardReview,
  }
}

export type ReviewSubmitState = ReturnType<typeof useReviewSubmit>
</script>

<script setup lang="ts">
import { Copy, Send } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import VerdictPicker from './VerdictPicker.vue'
import SubmoduleReviewChoices from './SubmoduleReviewChoices.vue'
import { draftFileKey } from '@/lib/diff/fileTree'

const props = defineProps<{
  state: ReviewSubmitState
  local?: boolean
  isOwnPr: boolean
  /** `fileKey`s of the files the review changes now, to flag drafts on files it no longer does. */
  changedKeys: Set<string>
}>()
const {
  pendingReview, dialog, submitPanelOpen, verdict, reviewBody, submitLoading, submoduleDrafts, submoduleChoices,
  submoduleDraftsLoading, submoduleDraftsError, submitBlocked, canSubmit, discardDialogOpen, discardLoading, flight,
  commands, commandName, loadSubmoduleDrafts, handleSubmitReview, copyLocalReview, sendLocalReview, handleDiscardReview,
} = props.state
</script>

<template>
  <Teleport to="body">
    <div
      v-if="flight"
      aria-hidden="true"
      class="send-off pointer-events-none fixed z-100 text-wow-2"
      :style="{ left: `${flight.x}px`, top: `${flight.y}px` }"
      @animationend="flight = null"
    >
      <Send class="size-8" />
    </div>
  </Teleport>

  <!-- ── Local review panel ─────────────────────────────────────────────── -->
  <Dialog v-if="local" :open="submitPanelOpen" @update:open="submitPanelOpen = $event">
    <DialogContent class="max-w-md max-h-[calc(100vh-2rem)] overflow-y-auto">
      <DialogHeader>
        <DialogTitle>Send comments</DialogTitle>
      </DialogHeader>
      <div v-if="dialog.comments.length" class="flex min-w-0 flex-col gap-1">
        <p class="text-xs font-medium text-muted-foreground">
          {{ dialog.comments.length }} pending comment{{ dialog.comments.length === 1 ? '' : 's' }}
        </p>
        <ul class="max-h-40 overflow-y-auto rounded-md border border-border text-xs">
          <li
            v-for="(c, i) in dialog.comments"
            :key="i"
            class="flex flex-col gap-0.5 border-b border-border px-2 py-1.5 last:border-b-0"
          >
            <span class="truncate font-mono text-muted-foreground">
              {{ c.path }}<template v-if="c.line">:{{ c.start_line ? `${c.start_line}–` : '' }}{{ c.line }}</template>
              <template v-if="c.submodule"> · submodule {{ c.submodule }}</template>
              <span v-if="!changedKeys.has(draftFileKey(c))" class="text-warning">· file no longer changed</span>
            </span>
            <span class="whitespace-pre-wrap break-words">{{ c.body }}</span>
          </li>
        </ul>
      </div>

      <div v-if="commands.length" class="flex items-center gap-2 text-sm">
        <span id="local-review-command" class="text-muted-foreground">Command</span>
        <Select v-model="commandName">
          <SelectTrigger aria-labelledby="local-review-command" class="h-8 flex-1">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-for="c in commands" :key="c.name" :value="c.name">{{ c.name }}</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <p v-else class="text-xs text-muted-foreground">Add a command in Settings to send comments straight to a tool such as a coding agent.</p>

      <DialogFooter>
        <Button variant="ghost" @click="submitPanelOpen = false">Cancel</Button>
        <Button variant="outline" class="gap-1.5" @click="copyLocalReview">
          <Copy class="h-3.5 w-3.5" /> Copy as markdown
        </Button>
        <Button v-if="commands.length" :disabled="submitLoading || !commandName" @click="sendLocalReview">
          {{ submitLoading ? 'Sending…' : `Send to ${commandName}` }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <!-- ── Submit review panel ────────────────────────────────────────────── -->
  <Dialog v-else :open="submitPanelOpen" @update:open="submitPanelOpen = $event">
    <DialogContent class="max-w-md max-h-[calc(100vh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] gap-0 p-0">
      <DialogHeader class="p-6 pb-4">
        <DialogTitle>Submit review</DialogTitle>
      </DialogHeader>
      <div class="flex min-h-0 flex-col gap-4 overflow-y-auto px-6 pb-4">
        <VerdictPicker v-model="verdict" name="verdict" label="Review verdict" :own-pr="isOwnPr" :disabled="!!pendingReview?.in_flight_review" class="mt-2" />

        <Textarea
          v-model="reviewBody"
          :disabled="!!pendingReview?.in_flight_review"
          placeholder="Leave a comment (optional)…"
          rows="4"
          class="text-sm resize-none"
          aria-label="Review body"
        />
        <p v-if="pendingReview?.in_flight_review" class="-mt-2 text-xs text-muted-foreground">An earlier submit may have reached GitHub; submit again to settle it.</p>

        <SubmoduleReviewChoices v-model:choices="submoduleChoices" :drafts="submoduleDrafts" @retry="loadSubmoduleDrafts(true)" />
        <p v-if="submoduleDraftsLoading" class="text-xs text-muted-foreground">Checking the comments on submodule files…</p>
        <div v-else-if="submoduleDraftsError" role="alert" class="flex items-center gap-2 text-xs text-destructive">
          <span class="min-w-0 flex-1">Couldn't check where the comments on submodule files go: {{ submoduleDraftsError }}</span>
          <Button variant="outline" size="xs" class="shrink-0" @click="loadSubmoduleDrafts(true)">Retry</Button>
        </div>

        <div v-if="dialog.comments.length" class="flex min-w-0 flex-col gap-1">
          <p class="text-xs font-medium text-muted-foreground">
            {{ dialog.comments.length }} pending comment{{ dialog.comments.length === 1 ? '' : 's' }}
            <span v-if="dialog.staleSha"> · will be posted on earlier commit {{ dialog.staleSha }}</span>
          </p>
          <ul class="rounded-md border border-border text-xs">
            <li
              v-for="(c, i) in dialog.comments"
              :key="i"
              class="flex flex-col gap-0.5 border-b border-border px-2 py-1.5 last:border-b-0"
            >
              <span class="truncate font-mono text-muted-foreground">
                {{ c.path }}<template v-if="c.line">:{{ c.start_line ? `${c.start_line}–` : '' }}{{ c.line }}</template>
                <template v-if="c.pointer"> (submodule pointer)</template>
                <template v-if="c.thread_id"> · reply</template>
                <template v-if="c.submodule"> · submodule {{ c.submodule }}</template>
                <span v-if="!c.thread_id && !changedKeys.has(draftFileKey(c))" class="text-warning">· file no longer in this PR</span>
              </span>
              <span class="whitespace-pre-wrap break-words">{{ c.body }}</span>
            </li>
          </ul>
        </div>
      </div>

      <DialogFooter class="border-t border-border px-6 py-4">
        <p v-if="submitBlocked && !submoduleDraftsLoading && !submoduleDraftsError" class="min-w-0 flex-1 self-center text-xs text-muted-foreground">{{ submitBlocked }}</p>
        <Button variant="ghost" @click="submitPanelOpen = false">Cancel</Button>
        <Button :disabled="!canSubmit" @click="handleSubmitReview">
          {{ submitLoading ? 'Submitting…' : 'Submit review' }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <!-- ── Discard confirmation ───────────────────────────────────────────── -->
  <Dialog :open="discardDialogOpen" @update:open="discardDialogOpen = $event">
    <DialogContent class="max-w-sm">
      <DialogHeader>
        <DialogTitle>Discard pending review?</DialogTitle>
      </DialogHeader>
      <p class="text-sm text-muted-foreground">
        <template v-if="dialog.comments.length">
          This will delete all {{ dialog.comments.length }} pending
          comment{{ dialog.comments.length !== 1 ? 's' : '' }} and cannot be undone.
        </template>
        <template v-else>This will delete what an unsettled earlier submit left pending on GitHub and cannot be undone.</template>
      </p>
      <DialogFooter>
        <Button variant="ghost" @click="discardDialogOpen = false">Keep review</Button>
        <Button variant="destructive" :disabled="discardLoading" @click="handleDiscardReview">
          {{ discardLoading ? 'Discarding…' : 'Discard review' }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>

<style scoped>
.send-off {
  filter: drop-shadow(0 0 0.75rem var(--color-wow-2));
  animation: send-off 900ms cubic-bezier(0.5, 0, 0.8, 0.5) both;
}
@keyframes send-off {
  0% { opacity: 0; scale: 0.4; translate: -50% -50%; }
  20% { opacity: 1; scale: 1.8; translate: calc(-50% - 1rem) calc(-50% + 1rem); }
  100% { opacity: 0; scale: 0.6; translate: calc(-50% + 45vw) calc(-50% - 60vh); }
}
</style>
