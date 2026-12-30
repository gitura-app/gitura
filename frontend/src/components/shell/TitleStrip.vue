<script setup lang="ts">
// Pages teleport into #title-strip-pr-actions (next to the PR title, only there while a PR is shown) and
// #title-strip-actions (right side). Both fade in their direct children, which overrides any animation class set on such a child.
import { computed, ref, useTemplateRef, watch } from 'vue'
import { ArrowLeft, ExternalLink } from '@lucide/vue'
import PRStateBadge from '@/components/pr/PRStateBadge.vue'
import PRStackMenu from '@/components/pr/PRStackMenu.vue'
import PRChecks from '@/components/pr/PRChecks.vue'
import PRCheckList from '@/components/pr/PRCheckList.vue'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { checksLabel } from '@/lib/pr/checks'
import WindowControls from './WindowControls.vue'
import { paneBack } from '@/composables/useMobile'
import type { PRRef } from '@/types/pr'

const props = defineProps<{ meta: PRRef | null; fallback: string; localLabel?: string; focused?: boolean; backLabel?: string }>()
const emit = defineEmits<{ (e: 'open-pr'): void; (e: 'open-review', item: PRRef): void; (e: 'back'): void }>()

// A page's open detail pane on a phone takes the arrow first, so it leaves the innermost view.
const back = computed(() =>
  paneBack.value ?? (!props.focused && (props.meta || props.localLabel || props.backLabel) ? { label: props.backLabel ?? 'Back to pull requests', go: () => emit('back') } : null),
)

const checksOpen = ref(false)
const content = useTemplateRef('content')
const shown = computed(() => (props.meta ? `${props.meta.owner}/${props.meta.repo}#${props.meta.number}` : props.localLabel ?? props.fallback))
// The badge PRStateBadge will pick, so it only crossfades when what it shows changes.
const badge = computed(() => (props.meta?.state === 'merged' || props.meta?.state === 'closed' ? props.meta.state : props.meta?.is_draft ? 'draft' : 'open'))
// The badge the open pull request last changed to: that one bursts, and shines if it is the merge.
const burst = ref<string | null>(null)
// A phone has no width to spare beside the actions, so the title wraps onto rows of its own under them.
const ownRow = 'max-md:order-last max-md:basis-full max-md:whitespace-normal max-md:line-clamp-2 max-md:leading-snug max-md:pb-0.5'

// Teleported actions are removed the instant their page unmounts, so what fades out is a copy of the strip taken before the
// change, laid over the live strip while that restarts its own fade-in.
watch(
  shown,
  () => {
    burst.value = null
    checksOpen.value = false
    const live = content.value
    // A view transition already crossfades the whole strip.
    if (!live || document.documentElement.dataset.vt) return
    const ghost = live.cloneNode(true) as HTMLElement
    ghost.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'))
    ghost.inert = true
    ghost.className = 'pointer-events-none absolute inset-0 flex items-stretch animate-out fade-out-0 animation-duration-fast fill-mode-forwards **:animate-none!'
    ghost.style.opacity = getComputedStyle(live).opacity
    ghost.addEventListener('animationend', () => ghost.remove())
    live.after(ghost)
    live.style.animation = 'none'
    void live.offsetWidth
    live.style.animation = ''
  },
  { flush: 'pre' },
)
</script>

<template>
  <div class="h-10 max-md:h-auto max-md:min-h-12 flex items-stretch shrink-0 border-b border-border select-none" style="--wails-draggable: drag">
    <div class="relative flex min-w-0 flex-1">
      <div ref="content" class="flex min-w-0 flex-1 items-stretch animate-in fade-in-0">
        <!-- Only moves what stays: when the state badge changes width, the actions after it glide. -->
        <TransitionGroup
          tag="div"
          :css="false"
          move-class="transition-transform ease-in-out"
          class="flex-1 min-w-[8.5rem] flex items-center gap-2 pr-2 max-md:flex-wrap max-md:gap-y-0.5 max-md:py-1.5"
          :class="meta || localLabel || back ? 'pl-2' : 'pl-4'"
        >
          <button
            v-if="back"
            key="back"
            class="group h-7 w-7 max-md:size-9 shrink-0 grid place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
            style="--wails-draggable: no-drag"
            :aria-label="back.label"
            :title="back.label"
            @click="back.go()"
          ><ArrowLeft class="h-4 w-4 transition-transform duration-slow ease-spring group-hover:-translate-x-1 group-active:scale-75" /></button>
          <template v-if="meta">
            <span :key="shown" :class="['text-sm truncate min-w-[4rem]', ownRow]" :title="`${meta.owner}/${meta.repo}#${meta.number} ${meta.title}`">
              <span class="text-muted-foreground">{{ meta.repo }} #{{ meta.number }}</span>
              <span class="font-medium ml-1.5" data-vt-title>{{ meta.title }}</span>
            </span>
            <span key="state" class="grid shrink-0">
              <Transition
                enter-active-class="wow-pop"
                leave-active-class="animate-out fade-out-0 zoom-out-90 animation-duration-fast"
                @enter="burst = badge"
              >
                <PRStateBadge
                  :key="badge"
                  :state="meta.state"
                  :is-draft="meta.is_draft"
                  class="col-start-1 row-start-1 justify-self-start"
                  :class="burst === 'merged' && badge === 'merged' && 'relative wow-sheen'"
                />
              </Transition>
              <span
                v-if="burst === badge"
                :key="badge"
                class="pointer-events-none relative col-start-1 row-start-1 rounded-full wow-ring"
                aria-hidden="true"
              />
            </span>
            <span v-if="meta.stack" key="stack" class="shrink-0 animate-in fade-in-0" style="--wails-draggable: no-drag">
              <PRStackMenu :pr="meta" :place="meta.stack" @open-review="(item) => emit('open-review', item)" />
            </span>
            <button
              v-if="meta.checks && meta.checks.state !== 'none'"
              key="checks"
              class="-mx-1 flex h-7 min-w-6 shrink-0 animate-in items-center justify-center rounded-md px-1 fade-in-0 hover:bg-accent max-md:h-9 max-md:min-w-9"
              style="--wails-draggable: no-drag"
              aria-haspopup="dialog"
              @click="checksOpen = true"
            ><PRChecks :checks="meta.checks" /></button>
            <div key="actions" class="flex shrink-0 items-center gap-2">
              <button
                class="h-7 w-7 max-md:size-9 shrink-0 grid place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
                style="--wails-draggable: no-drag"
                aria-label="Open on GitHub"
                title="Open on GitHub"
                @click="emit('open-pr')"
              ><ExternalLink class="h-3.5 w-3.5" /></button>
              <div id="title-strip-pr-actions" class="contents *:animate-in *:fade-in-0" style="--wails-draggable: no-drag" />
            </div>
          </template>
          <span v-else-if="localLabel" :key="shown" :class="['text-sm font-medium truncate min-w-[4rem]', ownRow]" :title="localLabel">{{ localLabel }}</span>
          <span v-else :key="shown" class="text-sm text-muted-foreground">{{ fallback }}</span>
        </TransitionGroup>
        <div class="flex items-center gap-0.5 pr-3 max-md:h-12 max-md:self-start" style="--wails-draggable: no-drag">
          <div id="title-strip-actions" class="contents *:animate-in *:fade-in-0" />
        </div>
      </div>
    </div>
    <WindowControls />
    <Dialog v-if="meta?.checks" v-model:open="checksOpen">
      <DialogContent class="max-h-[calc(100vh-2rem)] grid-rows-[auto_minmax(0,1fr)]">
        <DialogHeader>
          <DialogTitle>Checks</DialogTitle>
          <DialogDescription>{{ checksLabel(meta.checks) }}</DialogDescription>
        </DialogHeader>
        <PRCheckList :checks="meta.checks" :pr-url="meta.html_url" class="min-w-0 overflow-y-auto text-sm" />
      </DialogContent>
    </Dialog>
  </div>
</template>
