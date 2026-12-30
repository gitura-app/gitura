<script setup lang="ts">
import { nextTick, ref } from 'vue'
import { ChevronDown, FolderOpen } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { desktop } from '@/lib/platform/desktop'
import { errorMessage } from '@/lib/utils'

/** Picks the checkout a pull request's commands run in. */
const path = defineModel<string>({ required: true })

const root = ref<HTMLElement | null>(null)
const flash = ref(0)

async function browse(): Promise<void> {
  try {
    const selected = await (await desktop()).OpenFolderPicker('Select local repository folder', path.value)
    if (selected) path.value = selected
  } catch (err) {
    toast.error('Could not open the folder picker: ' + errorMessage(err))
  }
}

/** Draws the eye and the focus here. */
async function point(): Promise<void> {
  flash.value++
  await nextTick()
  root.value?.querySelector('button')?.focus()
}
defineExpose({ point })
</script>

<template>
  <span ref="root" class="relative flex min-w-0">
    <span v-if="flash" :key="flash" aria-hidden="true" class="pointer-events-none absolute inset-0 rounded-md wow-ring" />
    <Popover>
      <PopoverTrigger as-child>
        <Button variant="ghost" size="xs" class="min-w-0 shrink gap-1.5" aria-label="Local checkout for commands">
          <FolderOpen class="h-3.5 w-3.5 shrink-0" />
          <span class="text-muted-foreground shrink-0">Run in</span>
          <span class="font-mono truncate" :class="!path && 'text-muted-foreground italic font-sans'">{{ path || 'not set' }}</span>
          <ChevronDown class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent class="w-80 max-w-[calc(100vw-1rem)] p-2">
        <div class="flex items-center gap-2">
          <Input
            :model-value="path"
            placeholder="e.g. /home/you/code/web"
            class="h-8 text-xs font-mono"
            aria-label="Local repository path"
            @change="(e: Event) => (path = (e.target as HTMLInputElement).value)"
          />
          <Button variant="outline" size="sm" class="shrink-0" aria-label="Browse for local repository folder" @click="browse">Browse</Button>
        </div>
      </PopoverContent>
    </Popover>
  </span>
</template>
