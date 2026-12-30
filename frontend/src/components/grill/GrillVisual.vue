<script setup lang="ts">
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import { Composer, PageState, ShortcutHint } from '@/components/layout'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Textarea } from '@/components/ui/textarea'
import GuideMessageList from '@/components/guide/GuideMessageList.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { ROW_GLIDE, SWAP } from '@/components/motion/motion'
import { StageGrillAction, UnstageGrillAction } from '@/api/grill'
import type * as model from '@/types/model'
import { closed } from '@/lib/agents/grill'
import GrillStagedNote from './GrillStagedNote.vue'
import { act, onCtrlEnter, pending } from './act'

const props = defineProps<{ grill: model.GrillSession }>()

const visual = computed(() => props.grill.visual)
const feedback = computed(() => props.grill.staged.filter((a) => a.type === 'visual_feedback'))
const draft = ref('')

const { busy: adding, start: addFeedback } = pending(async () => {
  const text = draft.value.trim()
  if (!text) return
  if (await act(() => StageGrillAction(props.grill.id, { type: 'visual_feedback', text }), 'add the feedback') && draft.value.trim() === text) draft.value = ''
})

const unstage = (a: model.GrillAction) => act(() => UnstageGrillAction(props.grill.id, a.id ?? ''), 'remove the feedback')
</script>

<template>
  <aside data-vim-pane class="flex w-80 shrink-0 flex-col border-r border-border max-md:order-last max-md:h-2/5 max-md:w-full max-md:border-t max-md:border-r-0" aria-label="Feedback on the visual">
    <ScrollArea class="min-h-0 flex-1">
      <div class="px-4 pt-4 text-sm">
        <Transition v-bind="ROW_GLIDE">
          <div v-if="visual.messages.length" class="grid">
            <div class="min-h-0"><GuideMessageList :messages="visual.messages" class="pb-3" /></div>
          </div>
        </Transition>
        <GlideList v-slot="{ item: a }" :items="feedback" :item-key="(a) => a.id ?? ''">
          <div class="grid">
            <div class="min-h-0"><GrillStagedNote :text="a.text ?? ''" class="mb-3" @remove="unstage(a)" /></div>
          </div>
        </GlideList>
        <Transition v-bind="ROW_GLIDE">
          <div v-if="!visual.messages.length && !feedback.length" class="grid">
            <div class="min-h-0"><p class="pb-3 text-xs text-muted-foreground">Feedback you add here goes out with your next send, and the agent redraws with it.</p></div>
          </div>
        </Transition>
        <Composer v-if="!closed(grill)" class="-mx-4 px-4">
          <Textarea v-model="draft" aria-label="Feedback on the visual" placeholder="e.g. Put the streak count on the left" rows="2" @keydown="onCtrlEnter($event, addFeedback)" />
          <template #end>
            <ShortcutHint v-if="draft.trim()" keys="Ctrl+Enter" class="max-md:hidden">to add</ShortcutHint>
            <Button size="sm" variant="secondary" :disabled="!draft.trim()" @click="addFeedback"><BusyLabel :busy="adding">Add feedback</BusyLabel></Button>
          </template>
        </Composer>
      </div>
    </ScrollArea>
  </aside>
  <section data-vim-pane class="relative flex min-w-0 flex-1 flex-col" aria-label="Visual">
    <Transition v-bind="SWAP">
      <!-- No allow-same-origin: the agent's page runs its scripts but can't reach gitura. -->
      <iframe v-if="visual.version" :key="visual.version" sandbox="allow-scripts" :srcdoc="visual.html" :title="`Design ${visual.kind || 'visual'}, version ${visual.version}`" class="min-h-0 flex-1 bg-white" />
      <PageState v-else-if="visual.drawing" key="drawing" loading="The agent is drawing the first version…" />
      <PageState v-else key="none">No visual yet.</PageState>
    </Transition>
  </section>
</template>
