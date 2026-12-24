<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowLeft, ChevronDown, Eye, FileText, Loader2, RotateCcw, Send } from '@lucide/vue'
import { useEventListener, useIntervalFn, useNow } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { ScrollArea } from '@/components/ui/scroll-area'
import { PageState, PageToolbar, TitleActions } from '@/components/layout'
import GrillQuestionDetail from '@/components/grill/GrillQuestionDetail.vue'
import GrillQuestionList from '@/components/grill/GrillQuestionList.vue'
import GrillVisual from '@/components/grill/GrillVisual.vue'
import { act, pending } from '@/components/grill/act'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { SWAP } from '@/components/motion/motion'
import { desktop } from '@/lib/platform/desktop'
import { GetGrill, SendGrill, SetGrillSubagent, VisualizeGrill } from '@/api/grill'
import type * as model from '@/types/model'
import { onEvent } from '@/lib/platform/events'
import { busy as agentBusy, finishAsked, isOpen, listening, mainAction, sortQuestions, unsettled, type GrillMain, type GrillMenu } from '@/lib/agents/grill'
import { errorMessage } from '@/lib/utils'
import { serverBuild } from '@/lib/platform/serverBuild'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { useMobile, usePaneBack } from '@/composables/useMobile'

const props = defineProps<{ grillId: string }>()
const emit = defineEmits<{ (e: 'close'): void; (e: 'title', title: string): void }>()

const grill = ref<model.GrillSession | null>(null)
const loadError = ref('')

// Refreshes can overlap; only the latest one's answer counts.
let latest = 0
async function load(): Promise<void> {
  const seq = ++latest
  try {
    const g = await GetGrill(props.grillId)
    if (seq !== latest) return
    grill.value = g
    loadError.value = ''
    emit('title', g.topic)
  } catch (err) {
    if (seq !== latest) return
    if (errorMessage(err).startsWith('notfound:') && grill.value) emit('close')
    else loadError.value = errorMessage(err)
  }
}
useRefreshKey(load)

const selectedId = ref('')
const selected = computed(() => grill.value?.questions.find((q) => q.id === selectedId.value))
const mobile = useMobile()
// The first question that still needs an answer, until the user picks one; a new round keeps their pick. A phone starts on the list.
watch(
  [() => grill.value?.questions, mobile],
  ([qs]) => {
    if (mobile.value || !qs?.length || qs.some((q) => q.id === selectedId.value)) return
    const sorted = sortQuestions(qs)
    selectedId.value = (sorted.find(isOpen) ?? sorted[0]).id
  },
)

const showVisual = ref(false)
usePaneBack(() => !showVisual.value && !!selected.value, 'Back to questions', () => (selectedId.value = ''))
const confirming = ref(false)
const now = useNow({ scheduler: (cb) => useIntervalFn(cb, 1000) })

const finished = computed(() => grill.value?.status === 'finished')
const busy = computed(() => !!grill.value && agentBusy(grill.value))
const workingFor = computed(() => (grill.value ? Math.max(0, Math.round((now.value.getTime() - Date.parse(grill.value.working_since)) / 1000)) : 0))
const nobodyListens = computed(() => !!grill.value && !finished.value && !busy.value && !listening(grill.value, now.value.getTime()))
const unsettledCount = computed(() => (grill.value ? unsettled(grill.value.questions, grill.value.staged) : 0))
const openWarning = computed(() => {
  const n = unsettledCount.value
  return n ? `${n} ${n === 1 ? 'question has' : 'questions have'} no answer yet.` : ''
})
const action = computed(() =>
  mainAction({
    finished: finished.value,
    working: busy.value,
    docAsked: !!grill.value && finishAsked(grill.value),
    settled: !!grill.value?.settled,
    staged: grill.value?.staged.length ?? 0,
    unsettled: unsettledCount.value,
  }),
)

const { busy: sending, start: send } = pending(() => act(() => SendGrill(props.grillId, false), 'send'))
const openDoc = () => act(async () => (await desktop()).OpenGrillDoc(props.grillId), 'open the design doc')
const askFinish = () => (confirming.value = true)
// Opened from the menu, the dialog would return focus to the menu item, which is gone by then.
const moreActions = ref<{ $el: HTMLElement } | null>(null)
let refocus: HTMLElement | null = null
const askFinishFromMenu = () => {
  refocus = moreActions.value?.$el ?? null
  askFinish()
}
function restoreFocus(e: Event) {
  const el = refocus
  refocus = null
  if (!el?.isConnected) return
  e.preventDefault()
  el.focus()
}

// The dialog stays up until the send answers, so a failed one can be retried from it.
const { busy: finishing, start: finish } = pending(async () => {
  if (!(await act(() => SendGrill(props.grillId, true), 'send'))) return
  confirming.value = false
  showVisual.value = false
})

// `short` is the label on a phone, where the title shares the strip with it.
const MAIN: Record<GrillMain, { label: () => string; short: () => string; icon: typeof Send; run?: () => unknown }> = {
  // The server build can't read the agent's project, where the doc is written.
  openDoc: serverBuild()
    ? { label: () => 'Design doc written', short: () => 'Doc written', icon: FileText }
    : { label: () => 'Open design doc', short: () => 'Open doc', icon: FileText, run: openDoc },
  working: { label: () => `Working… ${workingFor.value}s`, short: () => `${workingFor.value}s`, icon: Loader2 },
  docAsked: { label: () => 'Finishing grill…', short: () => 'Finishing…', icon: FileText },
  send: { label: () => `Send ${grill.value?.staged.length ?? 0} to agent`, short: () => `Send ${grill.value?.staged.length ?? 0}`, icon: Send, run: send },
  sendDisabled: { label: () => 'Send to agent', short: () => 'Send', icon: Send },
  sendAndFinish: { label: () => 'Send and finish grill', short: () => 'Send and finish', icon: FileText, run: askFinish },
  finish: { label: () => 'Finish grill', short: () => 'Finish', icon: FileText, run: askFinish },
  askMore: { label: () => 'Ask for more questions', short: () => 'More questions', icon: Send, run: send },
}
const MENU: Record<Exclude<GrillMenu, null>, { label: string; run: () => unknown }> = {
  sendAndFinish: { label: 'Send and finish grill', run: askFinishFromMenu },
  finishNow: { label: 'Finish grill now', run: askFinishFromMenu },
  sendOnly: { label: 'Send only', run: send },
  askMore: { label: 'Ask for more questions', run: send },
}
const main = computed(() => MAIN[action.value.main])
const menu = computed(() => (action.value.menu ? MENU[action.value.menu] : null))

const visual = computed(() => grill.value?.visual)
// A failed first draw leaves no version, only its reason in the messages.
const hasVisual = computed(() => !!visual.value?.version || !!visual.value?.messages.length)
const { busy: opening, start: toggleVisual } = pending(async () => {
  if (showVisual.value || hasVisual.value) return void (showVisual.value = !showVisual.value)
  // Nothing to show yet: stay on the questions while the button's spinner shows the draw. The server set `drawing`
  // in the same request; mirroring it now keeps a second click from asking again before the refresh lands.
  if (visual.value && !visual.value.drawing && !finished.value && (await act(() => VisualizeGrill(props.grillId), 'ask for a visual'))) visual.value.drawing = true
})
const { busy: redrawing, start: redraw } = pending(() => act(() => VisualizeGrill(props.grillId), 'ask for a redraw'))
const setSubagent = (on: boolean) => act(() => SetGrillSubagent(props.grillId, on), 'change the setting')

// ⌘/Ctrl+Enter only ever sends: writing the design doc always goes through the confirm step.
useEventListener(window, 'keydown', (e: KeyboardEvent) => {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.repeat || sending.value || confirming.value) return
  const t = e.target
  // Not from a dialog over the page, nor from a note box holding text that hasn't been added yet.
  if ((t instanceof Element && t.closest('[role="dialog"]')) || (t instanceof HTMLTextAreaElement && t.value.trim())) return
  if (!grill.value?.staged.length || busy.value || finished.value || action.value.main === 'docAsked') return
  e.preventDefault()
  void send()
})

const off = onEvent<model.GrillUpdate>('grill:updated', (data) => {
  if (!data.session_id || data.session_id === props.grillId) void load()
})
onMounted(load)
onUnmounted(off)
</script>

<template>
  <PageState v-if="loadError && !grill" class="h-full" :error="loadError" @retry="load" />
  <div v-else-if="grill" class="flex h-full flex-col">
    <TitleActions>
      <div class="ml-1 flex justify-end">
        <Button size="xs" :variant="main.run ? 'default' : 'secondary'" :class="menu && 'rounded-r-none'" :disabled="!main.run" @click="main.run?.()">
          <component :is="main.icon" class="size-3.5" :class="action.main === 'working' && 'animate-spin'" aria-hidden="true" />
          <BusyLabel :busy="sending"><span class="max-md:hidden">{{ main.label() }}</span><span class="md:hidden">{{ main.short() }}</span></BusyLabel>
        </Button>
        <DropdownMenu v-if="menu">
          <DropdownMenuTrigger as-child>
            <Button ref="moreActions" size="xs" :variant="main.run ? 'default' : 'secondary'" class="rounded-l-none border-l border-background/20 px-2" aria-label="More actions">
              <ChevronDown class="size-3.5" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem @select="menu.run()">{{ menu.label }}</DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </TitleActions>
    <Dialog :open="confirming" @update:open="confirming = finishing || $event">
      <DialogContent class="max-w-sm" @close-auto-focus="restoreFocus">
        <DialogHeader>
          <DialogTitle>Finish the grill?</DialogTitle>
          <DialogDescription>
            The agent writes <code class="font-mono">{{ grill.doc }}</code> and ends the grill.
            <span v-if="openWarning" class="text-warning">{{ openWarning }}</span>
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button variant="ghost" :disabled="finishing" @click="confirming = false">Cancel</Button>
          <Button @click="finish"><FileText class="size-3.5" aria-hidden="true" /> <BusyLabel :busy="finishing">Finish grill</BusyLabel></Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
    <PageToolbar>
      <!-- The note replaces the intent rather than adding a third bar under the title strip. -->
      <p v-if="!showVisual && grill.note" class="min-w-0 flex-1 line-clamp-2 text-success animate-in fade-in-0" :title="grill.note">{{ grill.note }}</p>
      <p v-else-if="!showVisual" class="min-w-0 flex-1 truncate text-muted-foreground max-md:line-clamp-2 max-md:whitespace-normal animate-in fade-in-0" :title="grill.intent">{{ grill.intent }}</p>
      <template v-else-if="visual">
        <p class="min-w-0 flex-1 truncate text-muted-foreground animate-in fade-in-0">
          <span v-if="visual.version" class="font-mono">v{{ visual.version }}</span> {{ visual.note }}
        </p>
        <span v-if="visual.drawing" class="flex items-center gap-1.5 text-muted-foreground" role="status">
          <Loader2 class="size-3.5 animate-spin" aria-hidden="true" /> Drawing…
        </span>
        <Button v-else-if="!finished && (visual.out_of_date || !visual.version)" size="xs" variant="outline"  :title="visual.version ? 'Decisions changed since this was drawn' : undefined" @click="redraw">
          <RotateCcw class="size-3.5" aria-hidden="true" /> <BusyLabel :busy="redrawing">{{ visual.version ? 'Redraw' : 'Draw' }}</BusyLabel>
        </Button>
      </template>
      <span v-if="nobodyListens" role="img" class="size-2 shrink-0 rounded-full bg-warning animate-in fade-in-0" title="No agent is listening. Sends wait until one resumes." aria-label="No agent is listening. Sends wait until one resumes." />
      <label v-if="!finished" class="flex items-center gap-1.5 text-muted-foreground" title="The agent runs drawing and research in a subagent, which keeps the interview’s context small.">
        <Checkbox :model-value="grill.use_subagent" @update:model-value="(v) => setSubagent(v === true)" /> <span class="max-md:hidden">Use subagent</span><span class="md:hidden">Subagent</span>
      </label>
      <Button v-if="!finished || visual?.version" :variant="showVisual ? 'secondary' : 'outline'" size="xs" :disabled="!showVisual && visual?.drawing && !hasVisual" @click="toggleVisual">
        <ArrowLeft v-if="showVisual" class="size-3.5" aria-hidden="true" />
        <Loader2 v-else-if="visual?.drawing" class="size-3.5 animate-spin" aria-hidden="true" />
        <Eye v-else class="size-3.5" aria-hidden="true" />
        <BusyLabel :busy="opening">{{ showVisual ? 'Questions' : 'Visualize' }}</BusyLabel>
        <span v-if="!showVisual && visual?.out_of_date && !visual.drawing" class="size-1.5 rounded-full bg-warning" title="Out of date" />
      </Button>
    </PageToolbar>

    <div class="relative min-h-0 flex-1">
      <Transition v-bind="SWAP">
        <div v-if="showVisual" key="visual" class="flex h-full max-md:flex-col">
          <GrillVisual :grill="grill" />
        </div>
        <div v-else key="questions" class="flex h-full">
          <GrillQuestionList :grill="grill" :selected-id="selectedId" :mobile-hidden="!!selected" @select="(id) => (selectedId = id)" />
          <section data-vim-pane class="min-w-0 flex-1" :class="!selected && grill.questions.length > 0 && 'max-md:hidden'" aria-label="Question">
            <ScrollArea class="h-full">
              <GrillQuestionDetail v-if="selected" :grill="grill" :question="selected" :busy="busy" />
              <p v-else class="p-8 text-sm text-muted-foreground">The agent hasn’t asked anything yet.</p>
            </ScrollArea>
          </section>
        </div>
      </Transition>
    </div>
  </div>
</template>
