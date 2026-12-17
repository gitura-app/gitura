<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FileCheck2, GitFork, History, Info } from '@lucide/vue'
import { PageState } from '@/components/layout'
import { loaderShown } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import DiffFileView from './DiffFileView.vue'
import type { DiffReview } from '@/composables/useDiffReview'
import { toggleRef } from '@/composables/useToggles'
import type * as model from '@/types/model'
import { hideWhitespaceChanges, type LineSelection, type UnsentComments } from '@/lib/diff/diffLayout'
import { fileKey, flattenFileTree } from '@/lib/diff/fileTree'
import { BACKWARDS_NOTICE, DIVERGED_NOTICE, groupedTree, groupSubmodules, submoduleNotices } from '@/lib/diff/submodules'

const props = defineProps<{
  review: DiffReview
  active: boolean
  local?: boolean
  /** The shown file's threads and drafts; the rest pass straight to DiffFileView. */
  threads: model.CommentThreadDTO[]
  drafts: model.DraftCommentDTO[]
  draftsStale: boolean
  showThreads: boolean
  unsentComments: UnsentComments
  headSha: string
  submoduleRange?: string
  focus: LineSelection | null
  postComment: (comment: model.DraftCommentDTO, mode: 'draft' | 'immediate') => Promise<boolean>
}>()

const emit = defineEmits<{
  (e: 'resolve', rootId: number): void
  (e: 'unresolve', rootId: number): void
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
  (e: 'ran'): void
}>()

const { files, filesLoading, shownFile, currentFileKey, currentDiff, diffLoading, diffError, selectFile } = props.review

const notices = computed(() => (shownFile.value ? submoduleNotices(shownFile.value, files.value, !!props.local) : null))
const wrapLines = toggleRef('wrap_lines')
const hideWhitespace = toggleRef('hide_whitespace')
const shownDiff = computed(() =>
  hideWhitespace.value && currentDiff.value ? { ...currentDiff.value, hunks: hideWhitespaceChanges(currentDiff.value.hunks ?? []) } : currentDiff.value,
)

// Holding two diffs at once drops frames once either is large: then the old one goes in one frame and only the new one moves.
const HEAVY_DIFF_LINES = 200
const diffLines = (diff: model.ParsedDiffDTO | null) => (diff?.hunks ?? []).reduce((n, h) => n + h.lines.length, 0)
const heavySwap = ref(false)
watch(currentDiff, (next, previous) => {
  heavySwap.value = Math.max(diffLines(next), diffLines(previous)) > HEAVY_DIFF_LINES
}, { flush: 'sync' })

// A file further down the tree springs in from below, over the open one as it leaves upward; one further up, the other way.
// Transform only: fading a pane-sized diff while it moves halves the frame rate.
const treeOrder = computed(() => flattenFileTree(groupedTree(groupSubmodules(files.value)), new Set<string>()).flatMap((row) => (row.type === 'file' ? [fileKey(row.file)] : [])))
const swapDown = ref(true)
watch(() => shownFile.value && fileKey(shownFile.value), (next, previous) => {
  if (next && previous) swapDown.value = treeOrder.value.indexOf(next) > treeOrder.value.indexOf(previous)
}, { flush: 'sync' })
const fileSwap = computed(() => heavySwap.value
  ? {
      enterActiveClass: 'transition-[translate] duration-show ease-spring',
      enterFromClass: swapDown.value ? 'translate-y-10' : '-translate-y-10',
      leaveActiveClass: 'hidden',
    }
  : {
      enterActiveClass: 'bg-background transition-[translate,scale] duration-show ease-spring',
      enterFromClass: `${swapDown.value ? 'translate-y-24' : '-translate-y-24'} scale-95`,
      leaveActiveClass: 'pointer-events-none absolute inset-0 transition-[translate] duration-base',
      leaveToClass: swapDown.value ? '-translate-y-16' : 'translate-y-16',
    })

// Coming to the Files view wipes the diff in from behind a cover; re-keyed so every arrival replays it.
const wipe = ref(0)
watch(() => props.active && !!shownFile.value, (shown) => {
  if (shown && !reducedMotion()) wipe.value++
}, { immediate: true })

const fileView = ref<InstanceType<typeof DiffFileView> | null>(null)
defineExpose({ fileView })
</script>

<template>
  <div class="relative flex-1 flex flex-col min-h-0 overflow-hidden">
    <Transition v-bind="fileSwap" @before-leave="(el) => el.setAttribute('inert', '')">
      <!-- Diff error -->
      <PageState v-if="diffError" :error="diffError" :busy="diffLoading" @retry="currentFileKey && selectFile(currentFileKey)" />

      <!-- No file selected; blank while the first load runs, so the hint is not painted before the data -->
      <div v-else-if="!shownFile" class="flex flex-1">
        <template v-if="!filesLoading && !diffLoading">
          <PageState v-if="files.length">Select a file to view its diff</PageState>
          <PageState v-else :icon="FileCheck2" :title="local ? 'Nothing to review' : 'No changed files'">
            <p>{{ local ? 'This scope has no changes. Edit a file or pick another scope.' : 'This pull request does not change any files.' }}</p>
          </PageState>
        </template>
      </div>

      <!-- Diff content -->
      <DiffFileView
        data-vim-pane
        v-else
        ref="fileView"
        :key="fileKey(shownFile)"
        :inert="diffLoading || undefined"
        :file="shownFile"
        :diff="shownDiff"
        :commentable="true"
        :threads="threads"
        :drafts="drafts"
        :drafts-stale="draftsStale"
        :show-threads="showThreads"
        :wrap-lines="wrapLines"
        :unsent-comments="unsentComments"
        :head-sha="headSha"
        :submodule-range="submoduleRange"
        :focus="focus"
        class="flex-1 min-h-0 overflow-hidden"
        :post-comment="postComment"
        @resolve="emit('resolve', $event)"
        @unresolve="emit('unresolve', $event)"
        @reply-sent="emit('reply-sent', $event)"
        @ran="emit('ran')"
      >
        <template v-if="notices?.backwards || notices?.diverged || notices?.routing" #notices>
          <p v-if="notices.backwards" class="flex items-center gap-1.5 text-warning">
            <History class="h-3.5 w-3.5 shrink-0" />{{ BACKWARDS_NOTICE }}
          </p>
          <p v-if="notices.diverged" class="flex items-center gap-1.5 text-warning">
            <GitFork class="h-3.5 w-3.5 shrink-0" />{{ DIVERGED_NOTICE }}
          </p>
          <p v-if="notices.routing" class="flex items-center gap-1.5">
            <Info class="h-3.5 w-3.5 shrink-0" />
            <span>{{ notices.routing.text }}
              <a v-if="notices.routing.pr" :href="notices.routing.url" class="text-foreground underline underline-offset-2">{{ notices.routing.pr }}</a>{{ notices.routing.after }}</span>
          </p>
        </template>
      </DiffFileView>
    </Transition>
    <div v-if="wipe" :key="wipe" aria-hidden="true" class="diff-wipe pointer-events-none absolute inset-0 z-20 bg-background" @animationend="wipe = 0" />
    <PageState
      loading="Loading diff…"
      class="pointer-events-none absolute inset-0 z-10 bg-background transition-[opacity,visibility]"
      :class="loaderShown(diffLoading)"
    />
  </div>
</template>

<style scoped>
/* The cover slides off to the right behind a bar of light, so the diff under it never moves or repaints. */
.diff-wipe {
  animation: diff-wipe var(--transition-duration-show) var(--ease-out) both;
}
.diff-wipe::before {
  content: "";
  position: absolute;
  inset-block: 0;
  left: -3px;
  width: 3px;
  background: linear-gradient(var(--color-wow-1), var(--color-wow-2), var(--color-wow-3));
  box-shadow: 0 0 2rem 0.5rem color-mix(in oklab, var(--color-wow-2) 60%, transparent);
}
@keyframes diff-wipe {
  to { translate: 100% 0; }
}
</style>
