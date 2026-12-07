<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ArrowLeft, ChevronDown, Eye, FileText, Loader2, RotateCcw, Send } from '@lucide/vue'
import { useEventListener, useIntervalFn, useNow } from '@vueuse/core'
import { Events } from '@wailsio/runtime'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { ScrollArea } from '@/components/ui/scroll-area'
import GrillQuestionDetail from '@/components/grill/GrillQuestionDetail.vue'
import GrillQuestionList from '@/components/grill/GrillQuestionList.vue'
import GrillVisual from '@/components/grill/GrillVisual.vue'
import { act } from '@/components/grill/act'
import { GetGrill, OpenGrillDoc, SendGrill, SetGrillSubagent, VisualizeGrill } from '@/bindings/gitura/internal/app/app'
import type * as model from '@/bindings/gitura/internal/model'
import { busy as agentBusy, isOpen, listening, mainAction, sortQuestions, unsettled, type GrillMain, type GrillMenu } from '@/lib/grill'
import { errorMessage } from '@/lib/utils'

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

const selectedId = ref('')
const selected = computed(() => grill.value?.questions.find((q) => q.id === selectedId.value))
// The first question that still needs an answer, until the user picks one; a new round keeps their pick.
watch(
  () => grill.value?.questions,
  (qs) => {
    if (!qs?.length || qs.some((q) => q.id === selectedId.value)) return
    const sorted = sortQuestions(qs)
    selectedId.value = (sorted.find(isOpen) ?? sorted[0]).id
  },
)

const showVisual = ref(false)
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
  mainAction({ finished: finished.value, working: busy.value, staged: grill.value?.staged.length ?? 0, unsettled: unsettledCount.value }),
)

const send = () => act(() => SendGrill(props.grillId, false), 'send')
const openDoc = () => act(() => OpenGrillDoc(props.grillId), 'open the design doc')
const askFinish = () => (confirming.value = true)

async function finish() {
  confirming.value = false
  showVisual.value = false
  await act(() => SendGrill(props.grillId, true), 'send')
}

const MAIN: Record<GrillMain, { label: () => string; icon: typeof Send; run?: () => unknown }> = {
  openDoc: { label: () => 'Open design doc', icon: FileText, run: openDoc },
  working: { label: () => `Working… ${workingFor.value}s`, icon: Loader2 },
  send: { label: () => `Send ${grill.value?.staged.length ?? 0} to agent`, icon: Send, run: send },
  sendDisabled: { label: () => 'Send to agent', icon: Send },
  sendAndFinish: { label: () => 'Send and write design doc', icon: FileText, run: askFinish },
  finish: { label: () => 'Write design doc', icon: FileText, run: askFinish },
}
const MENU: Record<Exclude<GrillMenu, null>, { label: string; run: () => unknown }> = {
  sendAndFinish: { label: 'Send and write design doc', run: askFinish },
  finishNow: { label: 'Write design doc now', run: askFinish },
  sendOnly: { label: 'Send only', run: send },
}
const main = computed(() => MAIN[action.value.main])
const menu = computed(() => (action.value.menu ? MENU[action.value.menu] : null))

const visual = computed(() => grill.value?.visual)
async function toggleVisual() {
  if (!showVisual.value && visual.value && !visual.value.version && !visual.value.drawing && !finished.value) {
    if (!(await act(() => VisualizeGrill(props.grillId), 'ask for a visual'))) return
  }
  showVisual.value = !showVisual.value
}
const redraw = () => act(() => VisualizeGrill(props.grillId), 'ask for a redraw')
const setSubagent = (on: boolean) => act(() => SetGrillSubagent(props.grillId, on), 'change the setting')

// ⌘/Ctrl+Enter only ever sends: writing the design doc always goes through the confirm step.
let sending = false
useEventListener(window, 'keydown', async (e: KeyboardEvent) => {
  if (e.key !== 'Enter' || !(e.metaKey || e.ctrlKey) || e.repeat || sending) return
  const t = e.target
  // Not from a dialog over the page, nor from a note box holding text that hasn't been added yet.
  if ((t instanceof Element && t.closest('[role="dialog"]')) || (t instanceof HTMLTextAreaElement && t.value.trim())) return
  if (!grill.value?.staged.length || busy.value || finished.value) return
  e.preventDefault()
  sending = true
  try {
    await send()
  } finally {
    sending = false
  }
})

const off = Events.On('grill:updated', ({ data }) => {
  if (!data.session_id || data.session_id === props.grillId) void load()
})
onMounted(load)
onUnmounted(off)
</script>

<template>
  <div v-if="loadError && !grill" class="flex h-full flex-col items-center justify-center gap-3 p-6">
    <p class="text-sm text-destructive">{{ loadError }}</p>
    <Button size="sm" variant="outline" @click="load">Try again</Button>
  </div>
  <div v-else-if="grill" class="flex h-full flex-col">
    <div class="flex h-11 shrink-0 items-center gap-3 border-b border-border px-4">
      <template v-if="confirming">
        <p class="min-w-0 flex-1 truncate text-sm">
          Write <code class="font-mono text-xs">{{ grill.doc }}</code> and end the grill?
          <span v-if="openWarning" class="text-amber-600 dark:text-amber-400">{{ openWarning }}</span>
        </p>
        <Button size="sm" variant="ghost" @click="confirming = false">Cancel</Button>
        <Button size="sm" @click="finish"><FileText class="size-4" aria-hidden="true" /> Write design doc</Button>
      </template>
      <template v-else>
        <p v-if="!showVisual" class="min-w-0 flex-1 truncate text-sm text-muted-foreground" :title="grill.intent">{{ grill.intent }}</p>
        <template v-else-if="visual">
          <p class="min-w-0 flex-1 truncate text-sm text-muted-foreground">
            <span v-if="visual.version" class="font-mono text-xs">v{{ visual.version }}</span> {{ visual.note }}
          </p>
          <span v-if="visual.drawing" class="flex items-center gap-1.5 text-xs text-muted-foreground" role="status">
            <Loader2 class="size-3.5 animate-spin" aria-hidden="true" /> Drawing…
          </span>
          <Button v-else-if="!finished && (visual.out_of_date || !visual.version)" size="sm" variant="outline" :title="visual.version ? 'Decisions changed since this was drawn' : undefined" @click="redraw">
            <RotateCcw class="size-4" aria-hidden="true" /> {{ visual.version ? 'Redraw' : 'Draw' }}
          </Button>
        </template>
        <span v-if="nobodyListens" class="text-xs text-amber-600 dark:text-amber-400">No agent is listening. Sends wait until one resumes.</span>
        <label v-if="!finished" class="flex items-center gap-1.5 text-xs text-muted-foreground" title="The agent runs drawing and research in a subagent, which keeps the interview’s context small.">
          <Checkbox :model-value="grill.use_subagent" @update:model-value="(v) => setSubagent(v === true)" /> Use subagent
        </label>
        <Button v-if="!finished || visual?.version" :variant="showVisual ? 'secondary' : 'outline'" size="sm" @click="toggleVisual">
          <ArrowLeft v-if="showVisual" class="size-4" aria-hidden="true" />
          <Loader2 v-else-if="visual?.drawing" class="size-4 animate-spin" aria-hidden="true" />
          <Eye v-else class="size-4" aria-hidden="true" />
          {{ showVisual ? 'Questions' : 'Visualize' }}
          <span v-if="!showVisual && visual?.out_of_date && !visual.drawing" class="size-1.5 rounded-full bg-amber-500" title="Out of date" />
        </Button>
        <div class="flex">
          <Button size="sm" :variant="main.run ? 'default' : 'secondary'" :class="menu && 'rounded-r-none'" :disabled="!main.run" @click="main.run?.()">
            <component :is="main.icon" class="size-4" :class="action.main === 'working' && 'animate-spin'" aria-hidden="true" />
            {{ main.label() }}
          </Button>
          <DropdownMenu v-if="menu">
            <DropdownMenuTrigger as-child>
              <Button size="sm" :variant="main.run ? 'default' : 'secondary'" class="rounded-l-none border-l border-background/20 px-2" aria-label="More actions">
                <ChevronDown class="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem @select="menu.run()">{{ menu.label }}</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </template>
    </div>

    <p v-if="grill.note" class="border-b border-border bg-emerald-500/10 px-4 py-1.5 text-sm">{{ grill.note }}</p>

    <div class="flex min-h-0 flex-1">
      <GrillVisual v-if="showVisual" :grill="grill" />
      <template v-else>
        <GrillQuestionList :grill="grill" :selected-id="selectedId" @select="(id) => (selectedId = id)" />
        <section data-vim-pane class="min-w-0 flex-1" aria-label="Question">
          <ScrollArea class="h-full">
            <GrillQuestionDetail v-if="selected" :grill="grill" :question="selected" :busy="busy" />
            <p v-else class="p-8 text-sm text-muted-foreground">The agent hasn’t asked anything yet.</p>
          </ScrollArea>
        </section>
      </template>
    </div>
  </div>
</template>
