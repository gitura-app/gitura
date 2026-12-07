<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'
import PageToolbar from './PageToolbar.vue'

/** A list pane on the left of a page, 20rem wide unless a style width overrides it, with an optional toolbar. */
const props = withDefaults(defineProps<{ as?: 'aside' | 'nav' | 'section'; class?: HTMLAttributes['class'] }>(), { as: 'aside', class: undefined })
</script>

<template>
  <component :is="props.as" data-vim-pane :class="cn('flex min-h-0 w-80 shrink-0 flex-col border-r border-border', props.class)">
    <PageToolbar v-if="$slots.header"><slot name="header" /></PageToolbar>
    <slot />
  </component>
</template>
