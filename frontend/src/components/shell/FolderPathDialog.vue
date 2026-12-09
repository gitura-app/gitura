<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { folderPrompt } from '@/lib/pickFolder'

// Kept apart from folderPrompt so the title stays put while the dialog animates out.
const title = ref('')
const path = ref('')
watch(folderPrompt, (p) => {
  if (!p) return
  title.value = p.title
  path.value = p.path
})

const absolute = computed(() => /^(\/|[A-Za-z]:[\\/]|\\\\)/.test(path.value.trim()))

function close(chosen: string): void {
  folderPrompt.value?.resolve(chosen)
  folderPrompt.value = null
}
</script>

<template>
  <Dialog :open="!!folderPrompt" @update:open="(open: boolean) => !open && close('')">
    <DialogContent class="max-w-md">
      <form class="grid gap-4" @submit.prevent="absolute && close(path.trim())">
        <DialogHeader>
          <DialogTitle>{{ title }}</DialogTitle>
          <DialogDescription>Enter a folder’s full path on the machine gitura runs on. It may differ from the computer you’re using.</DialogDescription>
        </DialogHeader>
        <div class="grid gap-1.5">
          <Input v-model="path" aria-label="Folder path" placeholder="/home/alex/code/gitura" spellcheck="false" autocomplete="off" />
          <p v-if="path.trim() && !absolute" class="text-xs text-destructive">Enter a full path that starts with / or a drive letter.</p>
        </div>
        <DialogFooter>
          <Button type="button" variant="ghost" @click="close('')">Cancel</Button>
          <Button type="submit" :disabled="!absolute">Choose folder</Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
