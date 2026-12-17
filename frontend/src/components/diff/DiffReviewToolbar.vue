<script setup lang="ts">
import { computed } from 'vue'
import { ChevronLeft, ChevronRight, ListTree, MessageSquarePlus, Send, Trash2 } from '@lucide/vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import Reveal from '@/components/motion/Reveal.vue'
import { PageToolbar } from '@/components/layout'
import DiffFileListHeader from './DiffFileListHeader.vue'
import DiffDisplayMenu from './DiffDisplayMenu.vue'
import { useKeybindings, keyLabel } from '@/composables/useKeybindings'
import { toggleRef } from '@/composables/useToggles'
import type { DiffReview } from '@/composables/useDiffReview'
import type { ViewedMarks } from '@/composables/useViewedMarks'
import { fileKey, isPointer, repoOf } from '@/lib/diff/fileTree'
import type { UnsentComments } from '@/lib/diff/diffLayout'

const props = defineProps<{
  review: DiffReview
  viewed: ViewedMarks
  active: boolean
  local?: boolean
  showThreads: boolean
  unsentComments: UnsentComments
  /** Where the toolbar goes while the Files view is on screen; see DiffReviewView. */
  toolbarTarget?: string
  /** The file list's count and filter sit in the toolbar, over the list. */
  listHeaderInToolbar: boolean
  sidebarWidth: number
  /** On a phone, a file's diff is open in place of the file list. */
  diffOpen: boolean
  pendingCount: number
  canDiscard: boolean
}>()

const fileListOpen = defineModel<boolean>('fileListOpen', { required: true })

const emit = defineEmits<{
  (e: 'update:showThreads', value: boolean): void
  (e: 'comment-on-file'): void
  (e: 'discard'): void
  (e: 'submit'): void
}>()

const { files, visibleFiles, viewedError, loadViewed, filesLoading, hideViewed, hideTests, shownFile, currentFileIndex, canGoPrev, canGoNext, prevFile, nextFile, viewedSaving } = props.review
const { justViewed, toggleViewed } = props.viewed
const { bindings } = useKeybindings()
const wrapLines = toggleRef('wrap_lines')
const hideWhitespace = toggleRef('hide_whitespace')

const shownRepo = computed(() => (shownFile.value ? repoOf(shownFile.value) : ''))
const viewedLocalTitle = computed(() => {
  if (props.local || !shownFile.value?.viewed_local) return undefined
  const holder = files.value.find((f) => isPointer(f) && f.filename === shownRepo.value)
  if (holder?.submodule_pr) return `Kept in gitura only: this file is outside ${holder.submodule_pr}`
  return holder?.submodule_pr_unknown ? "Kept in gitura only: couldn't check this submodule for a pull request" : 'Kept in gitura only: this submodule has no pull request to mark it on'
})
const currentFilePosition = computed(() => currentFileIndex.value + 1)
const filePositionLabel = computed(() => (currentFilePosition.value > 0 ? `File ${currentFilePosition.value} of ${files.value.length}` : 'Select a file'))
const changeKeysHint = computed(() => `${keyLabel(bindings.value.prevChange)} ${keyLabel(bindings.value.nextChange)} step through changes`)
const shownDir = computed(() => shownFile.value?.filename.split('/').slice(0, -1).join('/') ?? '')
const shownBase = computed(() => shownFile.value?.filename.split('/').pop() ?? '')
const shownSending = computed(() => !!shownFile.value && !!props.unsentComments.get(fileKey(shownFile.value))?.sending)

function statusLabel(status: string): string {
  switch (status) {
    case 'added': return 'Added'
    case 'removed': return 'Deleted'
    case 'renamed': return 'Renamed'
    case 'copied': return 'Copied'
    case 'submodule': return 'Submodule'
    default: return 'Modified'
  }
}

function statusVariant(status: string): 'default' | 'secondary' | 'destructive' | 'outline' {
  switch (status) {
    case 'added': return 'default'
    case 'removed': return 'destructive'
    case 'renamed':
    case 'copied': return 'secondary'
    default: return 'outline'
  }
}
</script>

<template>
  <Teleport defer :to="toolbarTarget || 'body'" :disabled="!toolbarTarget || !active">
    <!-- A container, so at narrow widths the path gives way and secondary controls drop their labels. -->
    <PageToolbar class="@container" :class="toolbarTarget && active && 'min-h-0 min-w-0 flex-1 shrink border-0 p-0'">
      <!-- Open, it spans the file list's width, so the file's controls line up with its diff. -->
      <div
        class="flex shrink-0 items-center gap-2"
        :class="[
          listHeaderInToolbar && 'relative -ml-3 self-stretch border-r border-border px-3 max-md:mx-0 max-md:w-auto! max-md:border-r-0 max-md:px-0',
          !diffOpen && 'max-md:flex-1',
        ]"
        :style="listHeaderInToolbar ? { width: `${sidebarWidth}px` } : undefined"
      >
        <Button
          variant="ghost"
          size="icon-xs"
          class="max-md:hidden"
          :class="fileListOpen ? 'text-foreground' : 'text-muted-foreground'"
          :aria-pressed="fileListOpen"
          aria-label="File list"
          title="File list"
          @click="fileListOpen = !fileListOpen"
        ><ListTree class="size-4" /></Button>
        <DiffFileListHeader
          v-if="listHeaderInToolbar"
          :class="diffOpen && 'max-md:hidden'"
          :files="files"
          :viewed-error="viewedError"
          :loading="filesLoading && !files.length"
          @retry-viewed="loadViewed"
        />
        <DiffDisplayMenu
          v-model:hide-viewed="hideViewed"
          v-model:hide-tests="hideTests"
          v-model:wrap-lines="wrapLines"
          v-model:hide-whitespace="hideWhitespace"
          :show-threads="showThreads"
          :files="files"
          :visible-files="visibleFiles"
          :local="local"
          @update:show-threads="(v: boolean) => emit('update:showThreads', v)"
        />
      </div>
      <!-- The step buttons lead, so they stay put while the path's length changes from file to file. -->
      <div class="flex min-w-0 flex-1 items-center gap-1" :class="!diffOpen && 'max-md:hidden'">
        <Button variant="ghost" size="icon-xs" :disabled="!canGoPrev" aria-label="Previous file" :title="`Previous file (${keyLabel(bindings.prevFile)})`" @click="prevFile">
          <ChevronLeft class="h-4 w-4" />
        </Button>
        <Button variant="ghost" size="icon-xs" :disabled="!canGoNext" aria-label="Next file" :title="`Next file (${keyLabel(bindings.nextFile)})`" @click="nextFile">
          <ChevronRight class="h-4 w-4" />
        </Button>
        <template v-if="shownFile">
          <Badge :variant="statusVariant(shownFile.status)" size="sm" class="ml-1 max-md:hidden">
            {{ statusLabel(shownFile.status) }}
          </Badge>
          <!-- The directory truncates from its start, so the base name and the end of its folder stay. Re-keyed so the sheen plays for each file. -->
          <span
            :key="fileKey(shownFile)"
            class="relative flex min-w-0 font-mono text-xs font-medium wow-sheen"
            :title="`${shownFile.filename}\n${filePositionLabel} · ${changeKeysHint}`"
          >
            <span v-if="shownDir" class="min-w-0 truncate text-left text-muted-foreground [direction:rtl]"><bdi>{{ shownDir }}/</bdi></span>
            <span class="max-w-full shrink-0 truncate">{{ shownBase }}</span>
            <span class="sr-only">, {{ filePositionLabel }}</span>
          </span>
        </template>
        <span v-else class="truncate px-1 text-xs text-muted-foreground tabular-nums" :title="changeKeysHint">{{ filePositionLabel }}</span>
      </div>

      <!-- Left of the file actions, so revealing them moves nothing to their right. -->
      <Reveal axis="x" :open="pendingCount > 0" class="shrink-0" :class="{ '-ml-2': !pendingCount }">
        <Badge variant="secondary" size="sm" class="tabular-nums">
          {{ pendingCount }} pending
        </Badge>
      </Reveal>
      <Reveal axis="x" :open="canDiscard" class="shrink-0" :class="{ '-ml-2': !canDiscard }">
        <!-- The ring is inset because the reveal clips at the button's edge. -->
        <Button
          variant="ghost"
          size="icon-xs"
          class="text-destructive hover:text-destructive focus-visible:ring-inset"
          aria-label="Discard pending review"
          title="Discard pending review"
          @click="emit('discard')"
        >
          <Trash2 class="h-4 w-4" />
        </Button>
      </Reveal>
      <template v-if="shownFile">
        <span v-if="!shownFile.is_binary && shownFile.changes > 0" class="flex shrink-0 gap-2 px-1 tabular-nums max-md:hidden">
          <span class="text-diff-add">+{{ shownFile.additions }}</span>
          <span class="text-diff-del">-{{ shownFile.deletions }}</span>
        </span>
        <Button
          variant="ghost"
          size="icon-xs"
          class="text-muted-foreground"
          :class="!diffOpen && 'max-md:hidden'"
          title="Comment on this file"
          aria-label="Comment on this file"
          :disabled="shownSending"
          @click="emit('comment-on-file')"
        >
          <MessageSquarePlus />
        </Button>
        <label
          class="flex shrink-0 cursor-pointer select-none items-center gap-1.5 border-l border-border pl-2 text-muted-foreground"
          :class="!diffOpen && 'max-md:hidden'"
          :title="`${shownFile.viewed ? 'Mark as not viewed' : 'Mark as viewed and go to the next file'} (${keyLabel(bindings.toggleViewed)})`"
        >
          <span class="relative flex rounded-sm" :class="{ 'wow-ring': justViewed.has(fileKey(shownFile)) }">
            <Checkbox
              id="viewed-toggle"
              :model-value="shownFile.viewed"
              :disabled="viewedSaving.has(fileKey(shownFile))"
              @update:model-value="(v) => shownFile && toggleViewed(shownFile, v === true)"
            />
          </span>
          <span class="@max-3xl:sr-only" :title="viewedLocalTitle">Viewed<span v-if="viewedLocalTitle" class="sr-only"> (gitura only)</span></span>
          <!-- Always takes its room, so the checkbox doesn't move on files whose mark stays in gitura. -->
          <span
            aria-hidden="true"
            class="size-1.5 shrink-0 rounded-full bg-muted-foreground"
            :class="{ invisible: !viewedLocalTitle }"
            :title="viewedLocalTitle"
          />
        </label>
      </template>

      <!-- The filled variant has no border; a clear one keeps the width the outline variant has. -->
      <Button
        :variant="pendingCount > 0 ? 'default' : 'outline'"
        size="xs"
        :class="{ 'border border-transparent': pendingCount > 0 }"
        :disabled="local && pendingCount === 0"
        @click="emit('submit')"
      >
        <Send class="h-3.5 w-3.5" />
        <span v-if="local" class="@max-3xl:sr-only">Send comments</span>
        <!-- Both labels share one cell, so the button keeps its width when they swap. -->
        <span v-else class="grid text-center @max-3xl:sr-only">
          <span
            v-for="(label, pending) in ['Review changes', 'Finish review']"
            :key="label"
            class="[grid-area:1/1] transition-[opacity,visibility] duration-fast"
            :class="{ 'invisible opacity-0': (pendingCount > 0) !== !!pending }"
          >{{ label }}</span>
        </span>
      </Button>
    </PageToolbar>
  </Teleport>
</template>
