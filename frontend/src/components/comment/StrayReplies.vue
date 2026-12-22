<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { Button } from '@/components/ui/button'
import { SectionHeading } from '@/components/layout'
import ProposedReply, { rescueEdit } from './ProposedReply.vue'
import { proposalEdits, useProposals } from '@/composables/useProposals'
import { prMapKey } from '@/lib/pr/prKey'
import { useReviewPR } from '@/composables/useReviewTarget'
import type * as model from '@/types/model'

/** Over the thread list: the proposed replies whose thread is gone, or why the proposed replies couldn't be read. */
const props = defineProps<{
  threads: model.CommentThreadDTO[]
  /** Reads the threads again, as a reply can be for one newer than those loaded; false when that failed. */
  lookAgain: () => Promise<boolean>
}>()

const pr = useReviewPR()
const { proposals, loaded, error, reload, isSending } = useProposals(pr)

const lookedFor = reactive(new Set<number>())
const looking = new Set<number>()
const unplaced = computed(() => proposals.value.filter((p) => !props.threads.some((t) => t.root_id === p.thread_id)))
const strays = computed(() => unplaced.value.filter((p) => lookedFor.has(p.thread_id)))
watch(unplaced, async (list) => {
  const ids = list.map((p) => p.thread_id).filter((id) => !looking.has(id))
  if (!ids.length) return
  ids.forEach((id) => looking.add(id))
  if (await props.lookAgain()) ids.forEach((id) => lookedFor.add(id))
  else ids.forEach((id) => looking.delete(id))
}, { immediate: true })

// Also when it opens: a proposal can go away while its pull request is not on screen.
watch([proposals, loaded], ([list]) => {
  if (!loaded.value) return
  for (const [id, edit] of Object.entries(proposalEdits)) {
    if (edit.pr === prMapKey(pr) && !isSending(id) && !list.some((p) => p.id === id)) rescueEdit(id)
  }
}, { immediate: true })
</script>

<template>
  <div v-if="strays.length || error" class="max-h-1/2 shrink-0 space-y-2 overflow-y-auto border-b border-border p-3">
    <p v-if="error" role="alert" class="flex items-center gap-2 text-xs text-danger">
      <span class="min-w-0 flex-1 break-words">Could not load proposed replies: {{ error }}</span>
      <Button variant="outline" size="2xs" class="text-foreground" @click="reload()">Retry</Button>
    </p>
    <template v-if="strays.length">
      <SectionHeading>Replies without a thread</SectionHeading>
      <p class="text-xs text-muted-foreground">gitura can't find the threads these proposed replies answer. They may have been deleted.</p>
      <ProposedReply v-for="p in strays" :key="p.id" :proposal="p" />
    </template>
  </div>
</template>
