<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import { FolderX, RefreshCw, Terminal } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import DiffReviewView from '@/components/diff/DiffReviewView.vue'
import RunPanel from '@/components/run/RunPanel.vue'
import { reducedMotion, vPointer } from '@/components/motion/wow'
import type { UnsentComments } from '@/lib/diffLayout'
import { StartLocalReview, StopLocalReview } from '@/bindings/gitura/internal/app/app'
import type * as model from '@/bindings/gitura/internal/model'
import { Events } from '@wailsio/runtime'
import { loadCommands } from '@/composables/useCommands'

const props = withDefaults(defineProps<{
  path: string
  /** Set by a guided review: which changes to review, and the files and lines to open at. */
  base?: 'merge-base' | 'HEAD'
  /** The guided stop shown; a new stop on the same checkout starts again from its own base. */
  stopId?: string
  focus?: model.GuideFocus[]
  /** False while a guided review keeps this page mounted but hidden: its title-strip controls and shortcuts are off. */
  shown?: boolean
  /** Set by a guided review: the element its Files toolbar moves into. */
  toolbarTarget?: string
}>(), { shown: true })
const emit = defineEmits<{
  (e: 'sent', token: symbol, drafts: model.DraftCommentDTO[]): void
  (e: 'submitting', token: symbol): void
  (e: 'draft-adding', token: symbol): void
  (e: 'draft-added', token: symbol, draft: model.DraftCommentDTO): void
  (e: 'draft-edited', from: model.DraftCommentDTO, to: model.DraftCommentDTO): void
}>()

const savedBase = useLocalStorage<'merge-base' | 'HEAD'>('gitura.localBase', 'merge-base')
// A guided stop's base applies to that stop only, so it doesn't change the saved choice.
const stopBase = ref(props.base)
watch(() => props.stopId, () => (stopBase.value = props.base))
const base = computed({
  get: () => stopBase.value ?? savedBase.value,
  set: (v) => (props.base ? (stopBase.value = v) : (savedBase.value = v)),
})
const started = ref(false)
const starting = ref(false)
const error = ref('')
const refreshing = ref(false)
const runPanelOpen = ref(false)
const diffReviewRef = ref<InstanceType<typeof DiffReviewView> | null>(null)
const unsentComments: UnsentComments = reactive(new Map())

// The session this page started: stopping only it leaves alone one a page that replaced this one started.
const session = ref(0)
let unmounted = false

// A failed start keeps its message on screen until the retry answers. A call while one runs joins it, and it starts
// again if the scope or checkout changed meanwhile, so the diff never stays on a scope the selector no longer shows.
let startRun: Promise<void> | null = null
const scopeKey = () => `${props.path}\0${base.value}`
function start(): Promise<void> {
  if (startRun) return startRun
  starting.value = true
  startRun = (async () => {
    let used
    try {
      do {
        used = scopeKey()
        try {
          session.value = await StartLocalReview(props.path, base.value)
          if (unmounted) return void StopLocalReview(session.value)
          started.value = true
          error.value = ''
        } catch (err) {
          error.value = errorMessage(err)
        }
      } while (!unmounted && used !== scopeKey())
    } finally {
      starting.value = false
      startRun = null
    }
  })()
  return startRun
}

let reloadAgain = false
let refresh: Promise<void> | null = null

// A change landing mid-reload may be missing from it, so reload once more afterwards.
function reload(): Promise<void> {
  if (error.value || !started.value) return start()
  if (refresh) {
    reloadAgain = true
    return refresh
  }
  refreshing.value = true
  refresh = (async () => {
    try {
      do {
        reloadAgain = false
        await diffReviewRef.value?.reload()
      } while (reloadAgain)
    } catch (err) {
      toast.error('Could not refresh local changes: ' + errorMessage(err))
    } finally {
      refreshing.value = false
      refresh = null
    }
  })()
  return refresh
}

/** The other scope's changes spring in from the side that scope sits on: uncommitted from the right, the branch from the left. */
function slideIn(fromRight: boolean): void {
  const el: unknown = diffReviewRef.value?.$el
  if (reducedMotion() || !(el instanceof HTMLElement)) return
  const theme = getComputedStyle(el)
  el.animate(
    [{ translate: `${fromRight ? 8 : -8}rem 0` }, { translate: '0 0' }],
    { duration: parseFloat(theme.getPropertyValue('--transition-duration-show')), easing: theme.getPropertyValue('--ease-spring') },
  )
}

// The load the last scope or checkout change started.
let loading = Promise.resolve()
watch([base, () => props.path], ([scope], [previous]) => {
  loading = (async () => {
    await start()
    if (error.value) return
    await reload()
    if (scope !== previous) slideIn(scope === 'HEAD')
  })()
})

/** Settles once the files of the current scope have loaded, including a scope a new guided stop just reset. */
async function ready(): Promise<void> {
  // A stop change resets the scope in a watcher, which runs on the next tick.
  await nextTick()
  for (let p = loading; ; p = loading) {
    await p
    if (p === loading) return
  }
}

defineExpose({
  ready,
  showFocus: (f: model.GuideFocus) => diffReviewRef.value?.showFocus(f) ?? Promise.resolve(false),
  clearFocus: () => diffReviewRef.value?.clearFocus(),
  unsentCount: () => diffReviewRef.value?.unsentCount() ?? [...unsentComments.values()].filter((c) => !c.sending).length,
  draftsSettled: () => diffReviewRef.value?.draftsSettled() ?? Promise.resolve(),
  discardPendingReview: () => diffReviewRef.value?.discardPendingReview(),
})

const offChanged = Events.On('local:changed', () => void reload())
onMounted(() => {
  void start()
  void loadCommands()
})
onUnmounted(() => {
  unmounted = true
  offChanged()
  if (session.value) void StopLocalReview(session.value)
})
</script>

<template>
  <div class="flex flex-col h-full">
    <Teleport v-if="shown !== false" defer to="#title-strip-actions">
      <Select v-model="base">
        <SelectTrigger class="h-7 w-40 text-xs" aria-label="Changes to review" style="--wails-draggable: no-drag">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="merge-base">Branch changes</SelectItem>
          <SelectItem value="HEAD">Uncommitted</SelectItem>
        </SelectContent>
      </Select>
      <Button
        variant="ghost"
        size="icon"
        class="h-7 w-7 text-muted-foreground hover:text-foreground"
        aria-label="Refresh local changes"
        title="Refresh local changes"
        style="--wails-draggable: no-drag"
        @click="reload()"
      >
        <RefreshCw :class="['h-3.5 w-3.5', refreshing && 'animate-spin delay-200']" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        class="h-7 w-7"
        :class="runPanelOpen ? 'text-foreground' : 'text-muted-foreground hover:text-foreground'"
        :aria-expanded="runPanelOpen"
        aria-label="Run history"
        title="Run history"
        style="--wails-draggable: no-drag"
        @click="runPanelOpen = !runPanelOpen"
      >
        <Terminal class="h-3.5 w-3.5" />
      </Button>
    </Teleport>

    <div class="relative flex min-h-0 flex-1 flex-col">
      <Transition enter-active-class="animate-in fade-in-0" leave-active-class="absolute inset-0 animate-out fade-out-0 animation-duration-fast">
        <div v-if="error" v-pointer class="relative flex flex-1 flex-col items-center justify-center overflow-hidden p-6">
          <div class="wow-tilt wow-focus-in relative flex max-w-md flex-col items-center gap-3 rounded-xl border border-border bg-card/80 px-10 py-8 shadow-lg">
            <FolderX class="size-8 text-wow-3 wow-pop [--i:4]" aria-hidden="true" />
            <p class="text-sm text-destructive text-center">{{ error }}</p>
            <Button variant="outline" size="sm" @click="start()">
              <RefreshCw :class="starting && 'animate-spin delay-200'" />
              Retry
            </Button>
          </div>
        </div>
        <div v-else-if="!started" class="flex-1 flex items-center justify-center text-muted-foreground">
          <div class="relative rounded-full p-3 wow-glow animate-in fade-in-0 delay-200 fill-mode-backwards">
            <RefreshCw class="h-6 w-6 animate-spin" />
          </div>
        </div>
        <div v-else class="flex min-h-0 flex-1 flex-col overflow-hidden">
          <DiffReviewView
            ref="diffReviewRef"
            local
            :threads="[]"
            :show-threads="false"
            :is-own-pr="false"
            head-sha=""
            :active="shown !== false"
            :unsent-comments="unsentComments"
            class="flex-1 min-h-0 overflow-hidden"
            :focus="focus"
            :session="session"
            :toolbar-target="toolbarTarget"
            @ran="runPanelOpen = true"
            @sent="(token, drafts) => emit('sent', token, drafts)"
            @submitting="(token) => emit('submitting', token)"
            @draft-adding="(token) => emit('draft-adding', token)"
            @draft-added="(token, d) => emit('draft-added', token, d)"
            @draft-edited="(from, to) => emit('draft-edited', from, to)"
          />
          <RunPanel :open="runPanelOpen" @close="runPanelOpen = false" />
        </div>
      </Transition>
    </div>
  </div>
</template>
