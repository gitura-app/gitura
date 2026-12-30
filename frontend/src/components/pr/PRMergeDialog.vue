<script setup lang="ts">
import { computed } from 'vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import PRStackRow from '@/components/pr/PRStackRow.vue'
import { stackedRef, usePRStack } from '@/composables/usePRStack'
import type * as model from '@/types/model'
import type { PRId, PRRef } from '@/types/pr'

const props = defineProps<{
  pr: PRId
  /** The PR as it was on screen when the action was asked for. */
  asked: model.PullRequestSummary | null
  action: 'merge' | 'squash' | 'rebase' | 'close' | null
  label: string
  running: boolean
  error: string
  /** Counts the failures, so one that repeats shakes again. */
  failures: number
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{
  /** stack is what merges with a stacked PR, itself included; empty for any other. */
  (e: 'confirm', stack: model.StackedPR[]): void
  (e: 'open-review', item: PRRef): void
}>()

const stacked = computed(() => props.action !== 'close' && !!props.asked?.stack_number)
const { stack, error: stackError } = usePRStack(() => open.value && stacked.value, () => props.pr)
// What GitHub merges along with this PR, which comes last; null until known.
const merging = computed(() => {
  const all = stack.value ?? []
  const at = all.findIndex((p) => p.number === props.pr.number)
  return at < 0 ? null : all.slice(0, at + 1).filter((p) => p.state === 'open')
})
const stackProblem = computed(() => {
  if (stackError.value) return `Could not list the stack’s pull requests: ${stackError.value}`
  return stack.value && !merging.value ? 'This pull request is no longer in its stack. Refresh it, then merge again.' : ''
})
const count = computed(() => (stacked.value && merging.value?.length) || 1)

const title = computed(() => (count.value > 1 ? `${props.label} ${count.value} stacked pull requests?` : `${props.label}?`))
const text = computed(() => {
  const asked = props.asked
  if (!asked) return ''
  if (props.action === 'close') return `Close #${asked.number} without merging.`
  const fails = 'Fails if new commits were pushed since this PR was loaded.'
  if (!stacked.value) return `${props.label} ${asked.head_branch} into ${asked.base_branch}. ${fails}`
  if (merging.value && count.value === 1) return `This pull request is in a stack with no open ones below it, so it merges into ${asked.stack_base} on its own. ${fails}`
  return `This pull request is in a stack. Merging it also merges every open one below it into ${asked.stack_base}. ${fails}`
})

function openPR(item: model.StackedPR): void {
  open.value = false
  emit('open-review', stackedRef(props.pr, item))
}
</script>

<template>
  <Dialog :open="open" @update:open="(to: boolean) => { if (to || !running) open = to }">
    <DialogContent :class="stacked ? 'max-w-md' : 'max-w-sm'">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
      </DialogHeader>
      <div class="min-w-0">
        <DialogDescription>{{ text }}</DialogDescription>
        <p v-if="stacked && !stack && !stackError" role="status" class="pt-3 text-sm text-muted-foreground">Loading the stack…</p>
        <p v-else-if="stacked && stackProblem" role="alert" class="pt-3 text-sm text-danger">{{ stackProblem }}</p>
        <Transition v-bind="collapse">
          <div v-if="count > 1" :class="collapsible">
            <ul class="-mx-2 max-h-60 min-h-0 overflow-y-auto pt-2" aria-label="Pull requests that will merge">
              <li v-for="item in merging" :key="item.number">
                <component
                  :is="item.number === pr.number ? 'div' : 'button'"
                  :type="item.number === pr.number ? undefined : 'button'"
                  :disabled="item.number !== pr.number && running ? true : undefined"
                  class="flex w-full min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm max-md:py-2.5"
                  :class="item.number !== pr.number && 'hover:bg-accent/60 focus-visible:bg-accent/60 disabled:pointer-events-none'"
                  @click="item.number !== pr.number && openPR(item)"
                >
                  <PRStackRow :item="item" :current="item.number === pr.number" />
                </component>
              </li>
            </ul>
          </div>
        </Transition>
        <Transition v-bind="collapse">
          <div v-if="error" :class="collapsible">
            <div class="min-h-0"><p :key="failures" class="pt-2 text-sm text-danger wow-shake">{{ error }}</p></div>
          </div>
        </Transition>
      </div>
      <DialogFooter>
        <Button variant="ghost" :disabled="running" @click="open = false">Cancel</Button>
        <Button :variant="action === 'close' ? 'destructive' : 'default'" class="relative" :class="running && 'wow-glow'" :disabled="running || (stacked && !merging)" @click="emit('confirm', (stacked && merging) || [])">
          <BusyLabel :busy="running">{{ label }}</BusyLabel>
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
