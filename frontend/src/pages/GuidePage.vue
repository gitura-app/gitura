<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch, watchEffect } from 'vue'
import { ChevronDown, ChevronLeft, ChevronRight, Ellipsis, FolderOpen, PanelLeft, Save, Trash2 } from '@lucide/vue'
import { useEventListener, useLocalStorage } from '@vueuse/core'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { PageState, PageToolbar, SectionHeading, SidePane } from '@/components/layout'
import { SWAP } from '@/components/motion/motion'
import PaneResizer from '@/components/shell/PaneResizer.vue'
import GuideMessageList from '@/components/guide/GuideMessageList.vue'
import GuideStopPanel from '@/components/guide/GuideStopPanel.vue'
import GuideStopTable from '@/components/guide/GuideStopTable.vue'
import GuideSummary from '@/components/guide/GuideSummary.vue'
import GuideVerdictIcon from '@/components/guide/GuideVerdictIcon.vue'
import PRReviewPage from '@/pages/PRReviewPage.vue'
import LocalReviewPage from '@/pages/LocalReviewPage.vue'
import { desktop } from '@/lib/platform/desktop'
import {
  DeleteGuide,
  ExportGuide,
  FinishGuide,
  GetGuide,
  PostGuideMessage,
  PublishGuideReview,
  ReportGuideInlineComments,
  SetGuideComment,
  SetGuideVerdict,
} from '@/api/guide'
import type * as model from '@/types/model'
import { onEvent } from '@/lib/platform/events'
import { chordOf, keyLabel, useKeybindings } from '@/composables/useKeybindings'
import { usePaneWidth } from '@/composables/usePaneWidth'
import { useMobile, usePaneBack } from '@/composables/useMobile'
import { useReviewTabs } from '@/composables/useReviewTabs'
import { currentChoice, draftIdentity, draftsFor, forgetGuide, groupStops, moveDraft, parsePRRef, postedThisSession, readOrder, saveChain, sentByStop, targetKey, withPosted, writtenOn, type StopVerdict, type UnsavedComment } from '@/lib/agents/guide'
import { errorMessage } from '@/lib/utils'
import { openExternal } from '@/lib/platform/openExternal'
import { serverBuild } from '@/lib/platform/serverBuild'
import type { PRRef } from '@/types/pr'

const props = defineProps<{ guideId: string }>()
const emit = defineEmits<{
  (e: 'close'): void
  /** The PR the current stop shows, for the title strip and rail; null at the overview, summary or a local stop. */
  (e: 'update-pr-meta', meta: PRRef | null): void
  (e: 'title', title: string): void
}>()

const review = ref<model.GuideReview | null>(null)
const loadError = ref('')

const posted = postedThisSession(props.guideId)

// At most one reload waits for saves to settle, however many updates arrive meanwhile.
let reloadQueued = false
function reloadAfterSaves(): void {
  if (reloadQueued) return
  reloadQueued = true
  void saves.settled().then(() => {
    reloadQueued = false
    return load()
  })
}

const reads = readOrder()
async function load(): Promise<void> {
  try {
    const mark = saves.mark()
    const ticket = reads.start()
    const r = await GetGuide(props.guideId)
    // Read before a save landed: applying it would put back the verdict or comment the save replaced.
    if (!saves.current(mark)) return reloadAfterSaves()
    // Overlapping reads can resolve out of order; an older one would hide what a newer one showed.
    if (!reads.accept(ticket, r.last_seq)) return
    review.value = withPosted(r, posted)
    loadError.value = ''
    emit('title', review.value.title)
    void openSavedStop()
  } catch (err) {
    // A failed refresh keeps the review on screen, with the stop's unsent comments.
    if (review.value) toast.error('Could not refresh the review: ' + errorMessage(err))
    else loadError.value = errorMessage(err)
  }
}

// ── Steps: -1 is the overview, stops.length the summary ─────────────────────
const savedSteps = useLocalStorage<Record<string, number>>('gitura.guideSteps', {})
const step = ref(savedSteps.value[props.guideId] ?? -1)
watch(step, (s) => (savedSteps.value = { ...savedSteps.value, [props.guideId]: s }))
const stops = computed(() => review.value?.stops ?? [])
const stop = computed(() => stops.value[step.value] ?? null)
const lastStep = computed(() => stops.value.length)
// The shown stop's ID (null on the overview or summary), so stops an agent inserts don't shift the reviewer onto another.
let shownId: string | null = null
watch(step, (s) => (shownId = stops.value[s]?.id ?? null))
watch(stops, (list, old) => {
  if (!old.length) {
    shownId = list[step.value]?.id ?? null
    return
  }
  const i = shownId === null ? -1 : list.findIndex((s) => s.id === shownId)
  if (i >= 0) step.value = i
  else if (step.value >= 0) step.value = list.length
})
const stepLabel = computed(() => (stop.value ? `${step.value + 1} of ${stops.value.length} · ${stop.value.title}` : step.value < 0 ? 'Overview' : 'Summary'))

// The stop whose PR or checkout is mounted; it stays mounted over the overview and summary, so what is being written there survives.
const active = ref<model.GuideStop | null>(null)
// Maps, not objects: stop IDs come from tours, and one like "constructor" would read Object.prototype.
const localPaths = ref(new Map<string, string>())
const activePath = computed(() => (active.value ? localPaths.value.get(active.value.id) ?? '' : ''))
const activePR = computed<PRRef | null>(() => {
  const pr = active.value?.pr ? parsePRRef(active.value.pr) : null
  return pr && { ...pr, title: active.value?.title ?? '' }
})
const pane = ref<InstanceType<typeof PRReviewPage> | InstanceType<typeof LocalReviewPage> | null>(null)
// The server build never reads its own disk for a user, so a local stop opens only on the desktop.
const onDesktop = !serverBuild()

async function resolveLocal(s: model.GuideStop): Promise<void> {
  if (!onDesktop || !s.local || localPaths.value.has(s.id)) return
  try {
    localPaths.value.set(s.id, await (await desktop()).ResolveGuideLocal(props.guideId, s.id))
  } catch (err) {
    toast.error('Could not find the checkout: ' + errorMessage(err))
  }
}

async function chooseCheckout(): Promise<void> {
  const s = stop.value
  if (!s) return
  try {
    const path = await (await desktop()).OpenFolderPicker(`Choose the checkout for “${s.title}”`, localPaths.value.get(s.id) ?? '')
    if (!path) return
    guarded(await unsentLeaving(s, path), () => {
      localPaths.value.set(s.id, path)
      active.value = s
    })
  } catch (err) {
    toast.error('Could not open the folder picker: ' + errorMessage(err))
  }
}

// ── Leaving a PR or checkout with unsent comments ───────────────────────────
const guard = ref<{ count: number; pr: boolean; proceed: () => void } | null>(null)
const guardOpen = ref(false)
const discarding = ref(false)

/** What would be lost by replacing the mounted PR or checkout with `next`'s. */
async function unsentLeaving(next: model.GuideStop | undefined, path = next && localPaths.value.get(next.id)): Promise<number> {
  const moving = next && active.value && targetKey(next, path) !== targetKey(active.value, activePath.value)
  return moving ? unsentNow() : 0
}
// A draft still being added counts neither as sent nor as unsent, so wait for it to land first.
async function unsentNow(): Promise<number> {
  await pane.value?.draftsSettled()
  return pane.value?.unsentCount() ?? 0
}

function guarded(count: number, then: () => void): void {
  if (!count) return then()
  guard.value = { count, pr: !!active.value?.pr, proceed: then }
  guardOpen.value = true
}

async function go(to: number): Promise<void> {
  if (!review.value || to < -1 || to > lastStep.value) return
  const next = stops.value[to]
  if (next) await resolveLocal(next)
  guarded(await unsentLeaving(next), () => arrive(next ?? (to < 0 ? 'overview' : 'summary')))
}

// Takes the stop itself, not its index: an agent may insert stops while the checkout resolves or the guard waits.
function arrive(next: model.GuideStop | 'overview' | 'summary'): void {
  if (next === 'overview' || next === 'summary') {
    step.value = next === 'overview' ? -1 : lastStep.value
    return
  }
  const at = stops.value.findIndex((s) => s.id === next.id)
  if (at < 0) return
  step.value = at
  const same = active.value && targetKey(next, localPaths.value.get(next.id)) === targetKey(active.value, activePath.value)
  active.value = next
  // A new PR or checkout opens at the stop's focus itself; one already open is moved there, or off the last one.
  if (same) void moveFocus(next)
}

async function moveFocus(next: model.GuideStop): Promise<void> {
  // The stop may reset the checkout's scope, whose files must load before a focus can be found among them.
  if (pane.value && 'ready' in pane.value) await pane.value.ready()
  if (active.value?.id !== next.id) return
  if (next.focus?.[0]) void pane.value?.showFocus(next.focus[0])
  else pane.value?.clearFocus()
}

/**
 * Runs then once the stop's comment is saved and the reviewer has kept or discarded the mounted PR's or checkout's
 * unsent comments; for leaving the guide. A failed stop save keeps the reviewer here unless they choose to leave anyway.
 */
// A "Leave anyway" offer belongs to the attempt that made it: clicked later, from wherever, it would replay that exit.
let leaveOffer: string | number | undefined
const dropLeaveOffer = () => leaveOffer !== undefined && toast.dismiss(leaveOffer)
async function leave(then: () => void): Promise<void> {
  dropLeaveOffer()
  await saves.settled()
  const go = async () => guarded(await unsentNow(), then)
  if (!saveFailed()) return go()
  leaveOffer = toast.error("A stop's verdict or comment did not save. Leaving drops it.", { action: { label: 'Leave anyway', onClick: () => void go() }, duration: Infinity })
}
defineExpose({ leave })

async function discardAndGo(): Promise<void> {
  const then = guard.value?.proceed
  if (!then) return
  discarding.value = true
  try {
    // A PR's pending review outlives its page: what is dropped there is text not added to it yet.
    if (pane.value && 'discardPendingReview' in pane.value) await pane.value.discardPendingReview()
    guardOpen.value = false
    then()
  } catch (err) {
    toast.error('Could not discard the review: ' + errorMessage(err))
  } finally {
    discarding.value = false
  }
}

const { bindings } = useKeybindings()
useEventListener(window, 'keydown', (event: KeyboardEvent) => {
  if (event.defaultPrevented || document.activeElement?.closest('[role="dialog"]')) return
  const chord = chordOf(event)
  const dir = chord === bindings.value.nextStop ? 1 : chord === bindings.value.prevStop ? -1 : 0
  if (!dir) return
  event.preventDefault()
  void go(step.value + dir)
})

// What the mounted PR page last reported (title, state), shown while a PR stop is on screen.
const prMeta = ref<PRRef | null>(null)
watch([stop, prMeta], ([s, meta]) => emit('update-pr-meta', s?.pr ? meta : null))

// ── Verdicts, messages, inline comments ─────────────────────────────────────
// Bound calls run concurrently, so saves are chained: a note's clear and the verdict click right after it land in order.
const saves = saveChain()
// Stops whose last verdict or comment write failed, by what it wrote: a later comment save keeps the stored
// verdict, so it mustn't clear a failed verdict save, nor a verdict save a failed comment save of other text.
const failedVerdicts = new Set<string>()
const failedComments = new Set<string>()
// Comment text whose save failed, by stop, so the reload after the failure doesn't replace what was typed.
const unsaved = ref(new Map<string, UnsavedComment>())
const saveFailed = () => failedVerdicts.size + failedComments.size > 0
// Waits for queued saves; false, with a toast saying why, when one failed.
async function settled(then: string): Promise<boolean> {
  await saves.settled()
  if (!saveFailed()) return true
  toast.error(`A stop's verdict or comment did not save. Check the stops, then ${then} again.`)
  return false
}
// The PR head of the diff the reviewer sees at s, read when they act: a refresh may land before the save does.
function shownHead(s: model.GuideStop): string {
  return s.pr && active.value?.id === s.id ? (pane.value as { renderedHead?: string } | null)?.renderedHead ?? '' : ''
}
const verdictsBlocked = computed(() => {
  if (!stop.value?.pr || shownHead(stop.value)) return ''
  const failed = active.value?.id === stop.value.id && (pane.value as { loadFailed?: boolean } | null)?.loadFailed
  return failed ? "The PR's changes didn't load; refresh it to choose a verdict" : 'Loading the latest changes…'
})
function decide(stopId: string, verdict: StopVerdict, comment: string, revision: number): Promise<void> {
  const s = stops.value.find((x) => x.id === stopId)
  if (!s) return saves.settled()
  const head = shownHead(s)
  const edited = comment !== (s.comment ?? '')
  Object.assign(s, { verdict, comment })
  // A verdict save writes the comment too.
  const saved = queueSave(s, [failedVerdicts, failedComments], edited ? { text: comment, revision } : undefined, () => SetGuideVerdict(props.guideId, s.id, verdict, comment, head))
  if (verdict === 'approve' && stop.value?.id === s.id) void go(step.value + 1)
  return saved
}
// A comment edit keeps the stored verdict, which another window may have changed since this one loaded it.
function saveComment(stopId: string, comment: string, revision: number): Promise<void> {
  const s = stops.value.find((x) => x.id === stopId)
  if (!s) return saves.settled()
  s.comment = comment
  return queueSave(s, [failedComments], { text: comment, revision }, () => SetGuideComment(props.guideId, s.id, comment))
}
function queueSave(s: model.GuideStop, writes: Set<string>[], comment: UnsavedComment | undefined, call: () => Promise<void>): Promise<void> {
  return saves.add(() =>
    call()
      .then(() => {
        writes.forEach((set) => set.delete(s.id))
        unsaved.value.delete(s.id)
      })
      .catch((err) => {
        writes[0].add(s.id)
        if (comment !== undefined) unsaved.value.set(s.id, comment)
        toast.error('Could not save the stop: ' + errorMessage(err))
        void load()
      }),
  )
}

async function message(body: string, done: (sent: boolean) => void): Promise<void> {
  const id = stop.value?.id ?? ''
  try {
    await PostGuideMessage(props.guideId, id, body)
    // The panel may be gone by now (the reviewer moved on), so the sent draft is dropped here too.
    if (messageDrafts.value.get(id) === body) messageDrafts.value.delete(id)
    done(true)
  } catch (err) {
    toast.error('Could not send: ' + errorMessage(err))
    done(false)
  }
}

// Unsent messages to the agent by stop, and the summary's choices by PR, kept for this guide across remounts.
const kept = draftsFor(props.guideId)
const messageDrafts = ref(kept.messages)
const written = () => writtenOn(kept, active.value ? targetKey(active.value, activePath.value) : '')
const stopMessages = computed(() => review.value?.messages.filter((m) => m.stop_id === stop.value?.id) ?? [])
// An agent may write about the whole review rather than one stop; the overview shows those.
const reviewMessages = computed(() => review.value?.messages.filter((m) => !m.stop_id) ?? [])

// The stop each sending started from, by its token: the reviewer may move to another stop on the same change and
// send from there before GitHub answers the first. The page is keyed by review, so the stop ID is enough.
const sendingFrom = new Map<symbol, string>()
// A review sends every draft on the change, so each is reported at the stop it was written at.
async function reportSent(token: symbol, drafts: model.DraftCommentDTO[]): Promise<void> {
  const fallback = sendingFrom.get(token) || active.value?.id || ''
  sendingFrom.delete(token)
  for (const [id, list] of sentByStop(drafts, written(), fallback)) {
    try {
      await ReportGuideInlineComments(props.guideId, id, list.map((d) => ({ path: d.path, side: d.side, line: d.line, start_line: d.start_line, body: d.body })))
    } catch (err) {
      toast.error('Could not pass your comments to the agent: ' + errorMessage(err))
    }
  }
}
// The stop each draft add started from, by its token: the reviewer may move to another stop on the same change first.
const addingFrom = new Map<symbol, string>()
function noteDraft(token: symbol, d: model.DraftCommentDTO): void {
  const id = addingFrom.get(token)
  addingFrom.delete(token)
  if (id) written().set(draftIdentity(d), id)
}

// ── Summary ─────────────────────────────────────────────────────────────────
const busy = ref(false)
const summaryChoices = kept.summary
const VERDICT_POSTS: Record<string, string> = { APPROVE: 'Approve', COMMENT: 'Comment', REQUEST_CHANGES: 'Request changes' }

// "Post anyway" offers by PR. Each re-reads the summary when clicked, so it never sends text edited or unticked since.
const retryOffers = new Map<string, string | number>()
const retry = ref<model.GuidePublishChoice | null>(null)
function dropRetryOffer(pr: string): void {
  const id = retryOffers.get(pr.toLowerCase())
  if (id !== undefined) toast.dismiss(id)
  retryOffers.delete(pr.toLowerCase())
}
function offerRetry(attempt: model.GuidePublishChoice, message: string): void {
  dropRetryOffer(attempt.pr)
  const id = toast.error(`Could not post on ${attempt.pr}: ${message}`, {
    action: { label: 'Post anyway', onClick: () => confirmRetry(attempt) },
    duration: Infinity,
  })
  retryOffers.set(attempt.pr.toLowerCase(), id)
}
function confirmRetry(attempt: model.GuidePublishChoice): void {
  retryOffers.delete(attempt.pr.toLowerCase())
  const now = review.value ? currentChoice(review.value, summaryChoices, attempt.pr) : undefined
  if (!now || now.verdict !== attempt.verdict || now.body !== attempt.body) {
    void go(lastStep.value)
    toast(`The review for ${attempt.pr} changed; post it from the summary`)
    return
  }
  retry.value = now
}
async function postAnyway(): Promise<void> {
  const c = retry.value
  retry.value = null
  if (c) await publish([{ ...c, force: true }])
}

async function publish(choices: model.GuidePublishChoice[]): Promise<void> {
  busy.value = true
  try {
    if (!(await settled('post'))) return
    for (const c of choices) {
      try {
        const url = await PublishGuideReview(props.guideId, c)
        dropRetryOffer(c.pr)
        posted.add(url)
        if (review.value && !review.value.published.includes(url)) review.value.published.push(url)
        toast(`Review posted on ${c.pr}`, { action: { label: 'Open', onClick: () => openExternal(url) } })
      } catch (err) {
        const message = errorMessage(err)
        // An earlier post may have reached GitHub unseen; only the reviewer, having looked there, can send again.
        if (message.includes('Post anyway')) offerRetry(c, message)
        else toast.error(`Could not post on ${c.pr}: ${message}`)
      }
    }
  } finally {
    busy.value = false
  }
}

async function finish(): Promise<void> {
  busy.value = true
  try {
    if (!(await settled('finish'))) return
    const ticket = reads.start()
    const r = await FinishGuide(props.guideId)
    if (reads.accept(ticket, r.last_seq)) review.value = withPosted(r, posted)
    toast(r.agent ? 'Review finished; the agent has your verdicts' : 'Review finished')
  } catch (err) {
    toast.error('Could not finish: ' + errorMessage(err))
  } finally {
    busy.value = false
  }
}

// ── Save and delete ─────────────────────────────────────────────────────────
const saveOpen = ref(false)
const withResults = ref(false)
// Opting in once must not carry over to a later save meant for sharing.
watch(saveOpen, (open) => open && (withResults.value = false))
async function save(): Promise<void> {
  try {
    if (!(await settled('save'))) return
    if (!onDesktop) return await download()
    const path = await (await desktop()).SaveGuideFile(props.guideId, withResults.value)
    if (!path) return
    saveOpen.value = false
    toast(`Saved to ${path}`)
  } catch (err) {
    toast.error('Could not save the tour: ' + errorMessage(err))
  }
}

async function download(): Promise<void> {
  const file = await ExportGuide(props.guideId, withResults.value)
  const a = document.createElement('a')
  a.href = URL.createObjectURL(new Blob([file.content], { type: 'application/json' }))
  a.download = file.name
  a.click()
  // Revoked a moment later: some browsers still read the blob after click() returns.
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
  saveOpen.value = false
  toast(`Downloaded ${file.name}`)
}

async function remove(): Promise<void> {
  try {
    await DeleteGuide(props.guideId)
    forgetGuide(props.guideId)
    emit('close')
  } catch (err) {
    toast.error('Could not delete: ' + errorMessage(err))
  }
}

const panelOpen = useLocalStorage('gitura.guidePanel', true)
// A phone shows the stop's notes or its PR, one at a time: the notes first at each stop, the PR from a bottom-bar view.
const mobile = useMobile()
const phoneNotes = ref(true)
watch(step, () => (phoneNotes.value = true))
// Opening a PR, or moving its focus, sets the view itself; only the reviewer's own switch shows the PR.
let pageSetTab = false
watch(active, () => {
  pageSetTab = true
  void nextTick(() => (pageSetTab = false))
}, { flush: 'sync' })
const { reviewTab, uncoverReview } = useReviewTabs()
watch(reviewTab, () => {
  if (!pageSetTab) phoneNotes.value = false
})
const notesShown = computed(() => (mobile.value ? phoneNotes.value : panelOpen.value))
const uncover = () => { phoneNotes.value = false }
watchEffect(() => (uncoverReview.value = mobile.value && stop.value && phoneNotes.value ? uncover : null))
onUnmounted(() => {
  if (uncoverReview.value === uncover) uncoverReview.value = null
})
function toggleNotes(): void {
  if (mobile.value) phoneNotes.value = !phoneNotes.value
  else panelOpen.value = !panelOpen.value
}
function showFocus(f: model.GuideFocus): void {
  phoneNotes.value = false
  void pane.value?.showFocus(f)
}
usePaneBack(() => step.value >= 0, 'Back to stops', () => void go(-1))
const { width: panelWidth, min: panelMin, max: panelMax } = usePaneWidth('gitura.guidePanelWidth', 384, 280, 0.35, 640)

const off = onEvent<model.GuideUpdate>('guide:updated', (data) => {
  if (!data.review_id || data.review_id === props.guideId) void load()
})
// Once the first load succeeds, which may be a retry: the saved step only fits a stop list once there is one.
let opened = false
async function openSavedStop(): Promise<void> {
  if (opened) return
  opened = true
  if (step.value >= lastStep.value) step.value = lastStep.value
  if (stop.value) {
    await resolveLocal(stop.value)
    active.value = stop.value
  }
}
onMounted(load)
onUnmounted(() => {
  off()
  dropLeaveOffer()
  for (const id of retryOffers.values()) toast.dismiss(id)
})
</script>

<template>
  <div class="flex h-full flex-col">
    <PageToolbar class="gap-1 pl-0 max-md:flex-wrap">
      <!-- As wide as the notes panel, so the Files controls after it line up with the file list. -->
      <div class="flex min-w-0 shrink-0 items-center gap-1 pr-2 pl-3" :style="stop && notesShown && !mobile ? { width: `${panelWidth}px` } : undefined">
        <Button
          variant="ghost"
          size="icon-xs"
          :class="notesShown ? 'text-foreground' : 'text-muted-foreground'"
          :disabled="!stop"
          :aria-pressed="notesShown"
          aria-label="Stop notes"
          title="Stop notes"
          @click="toggleNotes"
        ><PanelLeft class="size-4" /></Button>
        <Button variant="ghost" size="icon-xs" :disabled="step <= -1" aria-label="Previous stop" :title="`Previous stop (${keyLabel(bindings.prevStop)})`" @click="go(step - 1)">
          <ChevronLeft class="size-4" />
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="xs" class="min-w-0 max-w-sm shrink gap-1.5 px-2 max-md:max-w-40" aria-label="Go to a stop">
              <GuideVerdictIcon v-if="stop" :verdict="stop.verdict" />
              <span class="truncate">{{ stepLabel }}</span>
              <ChevronDown class="size-3.5 shrink-0 text-muted-foreground" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" class="max-h-[70vh] w-80 overflow-y-auto">
            <DropdownMenuItem @select="go(-1)">Overview</DropdownMenuItem>
            <template v-for="g in groupStops(stops)" :key="g.group">
              <DropdownMenuSeparator />
              <DropdownMenuLabel v-if="g.group" class="text-xs text-muted-foreground">{{ g.group }}</DropdownMenuLabel>
              <DropdownMenuItem v-for="{ stop: s, index } in g.stops" :key="s.id" class="gap-2" @select="go(index)">
                <GuideVerdictIcon :verdict="s.verdict" /><span class="truncate">{{ index + 1 }}. {{ s.title }}</span>
              </DropdownMenuItem>
            </template>
            <DropdownMenuSeparator />
            <DropdownMenuItem @select="go(lastStep)">Summary</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <Button variant="ghost" size="icon-xs" :disabled="step >= lastStep" aria-label="Next stop" :title="`Next stop (${keyLabel(bindings.nextStop)})`" @click="go(step + 1)">
          <ChevronRight class="size-4" />
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger as-child>
            <Button variant="ghost" size="icon-xs" class="ml-auto text-muted-foreground" aria-label="Guided review actions"><Ellipsis class="size-4" /></Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem class="gap-2" @select="saveOpen = true"><Save class="size-4" />Save tour…</DropdownMenuItem>
            <DropdownMenuItem variant="destructive" @select="remove"><Trash2 />Delete review</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <!-- The shown PR's or checkout's Files toolbar moves in here, so a stop has one bar. -->
      <div id="guide-diff-toolbar" class="flex min-w-0 flex-1 items-center max-md:flex-auto" :class="stop && notesShown && 'max-md:hidden'" />
    </PageToolbar>

    <PageState v-if="loadError" :error="loadError" @retry="load" />

    <div v-else-if="review" class="flex min-h-0 flex-1">
      <template v-if="stop && notesShown">
        <SidePane class="overflow-hidden" :style="{ width: `${panelWidth}px` }">
          <GuideStopPanel
            :key="stop.id"
            :stop="stop"
            :messages="stopMessages"
            :agent="review.agent"
            :local-path="localPaths.get(stop.id)"
            :verdicts-blocked="verdictsBlocked"
            :unsaved="unsaved.get(stop.id)"
            :draft="messageDrafts.get(stop.id)"
            @update:draft="(t: string) => (t ? messageDrafts.set(stop!.id, t) : messageDrafts.delete(stop!.id))"
            @decide="decide"
            @comment="saveComment"
            @message="message"
            @focus="showFocus"
            @open-pr="activePR && openExternal(`https://github.com/${activePR.owner}/${activePR.repo}/pull/${activePR.number}`)"
            @pick-folder="chooseCheckout"
          />
        </SidePane>
        <PaneResizer v-model="panelWidth" label="Resize stop notes" :min="panelMin" :max="panelMax" />
      </template>

      <div class="relative min-w-0 flex-1" :class="stop && notesShown && 'max-md:hidden'">
        <div v-show="stop" class="absolute inset-0 flex flex-col">
          <PRReviewPage
            v-if="activePR"
            ref="pane"
            :key="`pr:${active?.pr}`"
            :pr-item="activePR"
            :focus="active?.focus ?? []"
            :shown="!!stop"
            toolbar-target="#guide-diff-toolbar"
            @update-pr-meta="(m) => (prMeta = m)"
            @sent="reportSent"
            @submitting="(token) => sendingFrom.set(token, active?.id ?? '')"
            @draft-adding="(token) => addingFrom.set(token, active?.id ?? '')"
            @draft-added="noteDraft"
            @draft-edited="(from, to) => moveDraft(written(), from, to)"
          />
          <LocalReviewPage
            v-else-if="active?.local && activePath"
            ref="pane"
            :key="`local:${activePath}:${active.local.base}`"
            :path="activePath"
            :base="active.local.base === 'HEAD' ? 'HEAD' : 'merge-base'"
            :stop-id="active.id"
            :focus="active.focus ?? []"
            :shown="!!stop"
            toolbar-target="#guide-diff-toolbar"
            @sent="reportSent"
            @submitting="(token) => sendingFrom.set(token, active?.id ?? '')"
            @draft-adding="(token) => addingFrom.set(token, active?.id ?? '')"
            @draft-added="noteDraft"
            @draft-edited="(from, to) => moveDraft(written(), from, to)"
          />
          <PageState v-else-if="active?.local && !onDesktop">
            <p>Open this tour in the desktop app to review local changes.</p>
          </PageState>
          <PageState v-else-if="active?.local">
            <p>No checkout of {{ active.local.repo || active.local.path }} was found on this machine.</p>
            <Button variant="outline" size="sm" class="gap-1.5" @click="chooseCheckout"><FolderOpen class="size-4" />Choose folder</Button>
          </PageState>
        </div>

        <Transition v-bind="SWAP">
          <div v-if="step < 0" key="overview" data-vim-pane class="absolute inset-0 overflow-y-auto">
            <div class="mx-auto flex max-w-3xl flex-col gap-6 p-6">
              <header>
                <h1 class="text-lg font-semibold">{{ review.title }}</h1>
                <p class="text-sm text-muted-foreground">{{ stops.length }} stops<template v-if="review.agent"> · prepared by an agent</template></p>
              </header>
              <PlainMarkdownBody v-if="review.intro_md" :content="review.intro_md" />
              <GuideStopTable :stops="stops" @select="go" />
              <section v-if="reviewMessages.length" class="space-y-2">
                <SectionHeading as="h2">Conversation</SectionHeading>
                <GuideMessageList :messages="reviewMessages" />
              </section>
              <div><Button @click="go(0)">Start with stop 1<ChevronRight class="size-4" /></Button></div>
            </div>
          </div>
          <div v-else-if="step >= lastStep" key="summary" data-vim-pane class="absolute inset-0 overflow-y-auto">
            <GuideSummary :review="review" :busy="busy" :kept="summaryChoices" @select="go" @publish="publish" @finish="finish" />
          </div>
        </Transition>
      </div>
    </div>

    <Dialog v-model:open="guardOpen">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Unsent comments</DialogTitle>
          <DialogDescription v-if="guard?.pr">
            {{ guard.count }} comment{{ guard.count === 1 ? " isn't" : "s aren't" }} in your review yet. Leaving this pull request
            drops them. Stay to add them, or discard them.
          </DialogDescription>
          <DialogDescription v-else>
            {{ guard?.count }} comment{{ guard?.count === 1 ? ' is' : 's are' }} still pending here. The next stop opens another
            change, which drops them. Stay to submit them from Files, or discard them.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" :disabled="discarding" @click="guardOpen = false">Stay</Button>
          <Button variant="destructive" :disabled="discarding" @click="discardAndGo"><BusyLabel :busy="discarding">Discard and continue</BusyLabel></Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!retry" @update:open="(open: boolean) => !open && (retry = null)">
      <DialogContent class="max-w-md">
        <DialogHeader>
          <DialogTitle>Post anyway?</DialogTitle>
          <DialogDescription>gitura couldn't confirm whether the earlier post reached {{ retry?.pr }}. Check the PR on GitHub first; this posts:</DialogDescription>
        </DialogHeader>
        <div v-if="retry" class="space-y-1 text-sm">
          <p class="font-medium">{{ VERDICT_POSTS[retry.effective || retry.verdict] ?? retry.verdict }}</p>
          <p v-if="retry.effective && retry.effective !== retry.verdict" class="text-xs text-muted-foreground">GitHub doesn't let you approve or request changes on your own PR</p>
          <p class="max-h-48 overflow-y-auto whitespace-pre-wrap rounded-md border border-border p-2 text-xs">{{ retry.body || '(no comment)' }}</p>
        </div>
        <DialogFooter>
          <Button variant="ghost" @click="retry = null">Cancel</Button>
          <Button :disabled="busy" @click="postAnyway"><BusyLabel :busy="busy">Post anyway</BusyLabel></Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>

    <Dialog v-model:open="saveOpen">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Save tour</DialogTitle>
          <DialogDescription>Saves this review as a tour.json file anyone can open in gitura.</DialogDescription>
        </DialogHeader>
        <label class="flex items-center gap-2 text-sm">
          <Checkbox v-model="withResults" />
          Include my verdicts, comments and conversation
        </label>
        <DialogFooter>
          <Button variant="ghost" @click="saveOpen = false">Cancel</Button>
          <Button @click="save">{{ onDesktop ? 'Save…' : 'Download' }}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
