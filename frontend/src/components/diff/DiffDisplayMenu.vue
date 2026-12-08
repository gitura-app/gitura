<script setup lang="ts">
import { computed } from 'vue'
import { SlidersHorizontal } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { isTestFile } from '@/lib/testFiles'
import type * as model from '@/bindings/gitura/internal/model'
import Reveal from '@/components/motion/Reveal.vue'

/** What the Files view shows: which files the list hides, and how each diff is drawn. */
const props = defineProps<{
  files: model.PRFileDTO[]
  /** The files left after the hide filters; defaults to all files. */
  visibleFiles?: model.PRFileDTO[]
  /** Reviewing a local working tree, which has no comment threads to show. */
  local?: boolean
}>()

const hideViewed = defineModel<boolean>('hideViewed', { default: false })
const hideTests = defineModel<boolean>('hideTests', { default: false })
const autoViewTests = defineModel<boolean>('autoViewTests', { default: false })
const showThreads = defineModel<boolean>('showThreads', { default: true })
const wrapLines = defineModel<boolean>('wrapLines', { default: false })
const hideWhitespace = defineModel<boolean>('hideWhitespace', { default: false })

const testCount = computed(() => props.files.filter((f) => isTestFile(f.filename)).length)
const viewedCount = computed(() => props.files.filter((f) => f.viewed).length)
const hiddenCount = computed(() => props.files.length - (props.visibleFiles ?? props.files).length)
const filtering = computed(() => hideViewed.value || hideTests.value)
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button
        variant="ghost"
        size="2xs"
        class="-mr-1.5 shrink-0 gap-1 px-1.5"
        :class="filtering ? 'text-primary' : 'text-muted-foreground'"
        :aria-label="filtering ? `Display options, ${hiddenCount} hidden` : 'Display options'"
        title="Display options"
      >
        <SlidersHorizontal class="h-3.5 w-3.5" />
        <Reveal axis="x" :open="hiddenCount > 0" class="tabular-nums" :class="{ '-ml-1': !hiddenCount }">{{ hiddenCount }} hidden</Reveal>
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="w-60">
      <DropdownMenuLabel class="text-xs font-normal text-muted-foreground">Files</DropdownMenuLabel>
      <DropdownMenuCheckboxItem v-model="hideViewed" @select.prevent>
        <span class="flex-1">Hide viewed files</span>
        <span class="text-xs text-muted-foreground tabular-nums">{{ viewedCount }}</span>
      </DropdownMenuCheckboxItem>
      <DropdownMenuCheckboxItem v-model="hideTests" @select.prevent>
        <span class="flex-1">Hide test files</span>
        <span class="text-xs text-muted-foreground tabular-nums">{{ testCount }}</span>
      </DropdownMenuCheckboxItem>
      <DropdownMenuCheckboxItem v-model="autoViewTests" :disabled="!hideTests" @select.prevent>
        Mark hidden tests as viewed
      </DropdownMenuCheckboxItem>
      <DropdownMenuSeparator />
      <DropdownMenuLabel class="text-xs font-normal text-muted-foreground">Diff</DropdownMenuLabel>
      <DropdownMenuCheckboxItem v-if="!local" v-model="showThreads" @select.prevent>
        Show comments
      </DropdownMenuCheckboxItem>
      <DropdownMenuCheckboxItem v-model="wrapLines" @select.prevent>
        Wrap lines
      </DropdownMenuCheckboxItem>
      <DropdownMenuCheckboxItem v-model="hideWhitespace" @select.prevent>
        Hide whitespace
      </DropdownMenuCheckboxItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
