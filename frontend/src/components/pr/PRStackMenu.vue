<script setup lang="ts">
import { ref } from 'vue'
import { Layers } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import PRStackRow from '@/components/pr/PRStackRow.vue'
import { stackedRef, usePRStack } from '@/composables/usePRStack'
import type { PRRef } from '@/types/pr'

const props = defineProps<{ pr: PRRef; place: NonNullable<PRRef['stack']> }>()
const emit = defineEmits<{ (e: 'open-review', item: PRRef): void }>()

const open = ref(false)
const { stack, error } = usePRStack(() => open.value, () => props.pr)
</script>

<template>
  <DropdownMenu v-model:open="open">
    <DropdownMenuTrigger as-child>
      <button
        type="button"
        class="-mx-1 flex h-7 items-center rounded-md px-1 hover:bg-accent data-[state=open]:bg-accent max-md:h-9"
        :title="`Pull request ${place.position} of ${place.size} in a stack that merges into ${place.base}`"
      >
        <Badge variant="secondary"><Layers aria-hidden="true" /><span><span class="max-md:sr-only">Stack </span>{{ place.position }} of {{ place.size }}</span></Badge>
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="start" :collision-padding="8" class="w-96 max-w-[calc(100vw-1rem)]">
      <DropdownMenuLabel>Stack into {{ place.base }}</DropdownMenuLabel>
      <p v-if="error" role="alert" class="px-2 py-1.5 text-sm text-danger">Could not load the stack: {{ error }}</p>
      <p v-else-if="!stack" role="status" class="px-2 py-1.5 text-sm text-muted-foreground">Loading the stack…</p>
      <DropdownMenuItem
        v-for="item in stack ?? []"
        :key="item.number"
        class="data-[disabled]:opacity-100 max-md:py-2.5"
        :disabled="item.number === pr.number"
        :aria-current="item.number === pr.number || undefined"
        @select="emit('open-review', stackedRef(pr, item))"
      >
        <PRStackRow :item="item" :current="item.number === pr.number" />
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
