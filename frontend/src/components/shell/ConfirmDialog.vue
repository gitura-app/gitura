<script setup lang="ts">
import { ref, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import { errorMessage } from '@/lib/utils'

/** Asks before something destructive, described in the slot. It can't be closed while `action` runs, and stays open with the reason when that fails. */
const props = withDefaults(defineProps<{ title: string; confirm: string; cancel?: string; action: () => Promise<void> }>(), { cancel: 'Cancel' })
const open = defineModel<boolean>('open', { required: true })

const running = ref(false)
const error = ref('')
// Reset on opening rather than on closing, so the dialog keeps its look while it fades out.
watch(open, (to) => {
  if (to) [running.value, error.value] = [false, '']
})

async function run(): Promise<void> {
  running.value = true
  error.value = ''
  try {
    await props.action()
    open.value = false
  } catch (err) {
    error.value = errorMessage(err)
    running.value = false
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="(to: boolean) => { if (to || !running) open = to }">
    <DialogContent class="max-w-sm">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
        <div>
          <DialogDescription><slot /></DialogDescription>
          <Transition v-bind="collapse">
            <div v-if="error" :class="collapsible">
              <div class="min-h-0"><p role="alert" class="pt-2 text-sm text-danger wow-shake">{{ error }}</p></div>
            </div>
          </Transition>
        </div>
      </DialogHeader>
      <DialogFooter>
        <Button variant="ghost" :disabled="running" @click="open = false">{{ cancel }}</Button>
        <Button variant="destructive" :disabled="running" @click="run"><BusyLabel :busy="running">{{ confirm }}</BusyLabel></Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
