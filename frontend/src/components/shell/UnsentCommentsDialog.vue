<script setup lang="ts">
import { ref } from 'vue'
import ConfirmDialog from './ConfirmDialog.vue'

/** What an open review exposes about the comments that leaving it would drop. */
interface ReviewPane {
  unsentCount: () => number
  draftsSettled: () => Promise<void>
  /** Only a local review's: a pull request's pending review outlives its page. */
  discardPendingReview?: () => Promise<void> | undefined
}

const asked = ref<{ count: number; local: boolean; discard: () => Promise<void> } | null>(null)
const open = ref(false)

/** Runs `then` at once when `pane` has no unsent comments, else after the user agrees to drop them. */
async function guard(pane: ReviewPane | null | undefined, then: () => void): Promise<void> {
  // A draft still being added counts neither as sent nor as unsent, so wait for it to land first.
  await pane?.draftsSettled()
  const count = pane?.unsentCount() ?? 0
  if (!pane || !count) return then()
  asked.value = {
    count,
    local: 'discardPendingReview' in pane,
    discard: async () => {
      await pane.discardPendingReview?.()
      then()
    },
  }
  open.value = true
}
defineExpose({ guard })
</script>

<template>
  <ConfirmDialog v-if="asked" v-model:open="open" title="Unsent comments" cancel="Stay" confirm="Discard and continue" :action="asked.discard">
    <template v-if="asked.local">
      {{ asked.count }} comment{{ asked.count === 1 ? ' is' : 's are' }} still pending here. Leaving these changes drops {{ asked.count === 1 ? 'it' : 'them' }}.
    </template>
    <template v-else>
      {{ asked.count }} comment{{ asked.count === 1 ? ' isn’t' : 's aren’t' }} in your review yet. Leaving this pull request drops {{ asked.count === 1 ? 'it' : 'them' }}.
    </template>
  </ConfirmDialog>
</template>
