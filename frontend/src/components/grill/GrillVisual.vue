<script setup lang="ts">
import { computed, ref } from 'vue'
import { Loader2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Textarea } from '@/components/ui/textarea'
import GuideMessageList from '@/components/guide/GuideMessageList.vue'
import { StageGrillAction, UnstageGrillAction } from '@/bindings/gitura/internal/app/app'
import { GrillAction } from '@/bindings/gitura/internal/model'
import type * as model from '@/bindings/gitura/internal/model'
import GrillStagedNote from './GrillStagedNote.vue'
import { act, onEnter } from './act'

const props = defineProps<{ grill: model.GrillSession }>()

const visual = computed(() => props.grill.visual)
const feedback = computed(() => props.grill.staged.filter((a) => a.type === 'visual_feedback'))
const draft = ref('')

async function addFeedback() {
  const text = draft.value.trim()
  if (!text) return
  if (await act(() => StageGrillAction(props.grill.id, new GrillAction({ type: 'visual_feedback', text })), 'add the feedback') && draft.value.trim() === text) draft.value = ''
}

const unstage = (a: GrillAction) => act(() => UnstageGrillAction(props.grill.id, a.id ?? ''), 'remove the feedback')
</script>

<template>
  <section data-vim-pane class="flex min-w-0 flex-1 flex-col" aria-label="Visual">
    <!-- No allow-same-origin: the agent's page runs its scripts but can't reach gitura. -->
    <iframe v-if="visual.version" :key="visual.version" sandbox="allow-scripts" :srcdoc="visual.html" :title="`Design ${visual.kind || 'visual'}, version ${visual.version}`" class="min-h-0 flex-1 bg-white" />
    <div v-else class="grid flex-1 place-items-center p-6 text-sm text-muted-foreground" role="status">
      <p v-if="visual.drawing" class="flex items-center gap-2"><Loader2 class="size-4 animate-spin" aria-hidden="true" /> The agent is drawing the first version…</p>
      <p v-else>No visual yet.</p>
    </div>
  </section>
  <aside data-vim-pane class="flex w-80 shrink-0 flex-col border-l border-border" aria-label="Feedback on the visual">
    <ScrollArea class="min-h-0 flex-1">
      <div class="space-y-3 p-4 text-sm">
        <GuideMessageList v-if="visual.messages.length" :messages="visual.messages" />
        <GrillStagedNote v-for="a in feedback" :key="a.id" :text="a.text ?? ''" @remove="unstage(a)" />
        <p v-if="!visual.messages.length && !feedback.length" class="text-xs text-muted-foreground">Feedback you add here goes out with your next send, and the agent redraws with it.</p>
      </div>
    </ScrollArea>
    <div v-if="grill.status !== 'finished'" class="space-y-2 border-t border-border p-3">
      <Textarea v-model="draft" aria-label="Feedback on the visual" placeholder="e.g. Put the streak count on the left" rows="2" @keydown.enter.exact="onEnter($event, addFeedback)" />
      <Button size="sm" variant="secondary" :disabled="!draft.trim()" @click="addFeedback">Add feedback</Button>
    </div>
  </aside>
</template>
