<script setup lang="ts">
import { computed, reactive } from 'vue'
import { Bot, Columns2, Loader2, MessageCircleQuestion } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import GuideMessageList from '@/components/guide/GuideMessageList.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import GlideList from '@/components/motion/GlideList.vue'
import { ROW_GLIDE } from '@/components/motion/motion'
import { AskGrill, ExploreGrill, StageGrillAction, UnstageGrillAction } from '@/bindings/gitura/internal/app/app'
import { GrillAction } from '@/bindings/gitura/internal/model'
import type * as model from '@/bindings/gitura/internal/model'
import { replying, stagedFor } from '@/lib/grill'
import GrillStagedNote from './GrillStagedNote.vue'
import { act, onEnter, pending } from './act'

const props = defineProps<{ grill: model.GrillSession; question: model.GrillQuestion; busy: boolean }>()

const finished = computed(() => props.grill.status === 'finished')
const q = computed(() => props.question)
const notes = computed(() => stagedFor(props.grill.staged, q.value.id).filter((a) => a.type === 'note'))
const explored = computed(() => q.value.explore.length > 0)
const canExplore = computed(() => !!q.value.options?.length && !explored.value && !q.value.exploring)

// Kept per question while the page is open, so switching questions keeps a half-written note.
const drafts = reactive<Record<string, string>>({})
const draft = computed(() => drafts[q.value.id]?.trim() ?? '')

const { busy: adding, start: addToSend } = pending(async () => {
  const text = draft.value
  if (!text) return
  const id = q.value.id
  if (await act(() => StageGrillAction(props.grill.id, new GrillAction({ type: 'note', question_id: id, text })), 'add the note')) clearDraft(id, text)
})

const { busy: asking, start: askNow } = pending(async () => {
  const text = draft.value
  if (!text || props.busy) return
  const id = q.value.id
  if (await act(() => AskGrill(props.grill.id, id, text), 'ask the agent')) clearDraft(id, text)
})

// Text typed while the request ran stays.
function clearDraft(id: string, sent: string) {
  if (drafts[id]?.trim() === sent) drafts[id] = ''
}

const unstage = (a: GrillAction) => act(() => UnstageGrillAction(props.grill.id, a.id ?? ''), 'remove the note')
const { busy: comparing, start: explore } = pending(() => act(() => ExploreGrill(props.grill.id, q.value.id), 'ask for a comparison'))
</script>

<template>
  <section class="border-t border-border pt-4" aria-label="Discussion">
    <!-- Keyed on the question, so a switch swaps the feed at once and only what arrives on this question glides in. -->
    <div :key="q.id">
      <Transition v-bind="ROW_GLIDE">
        <div v-if="explored" class="grid">
          <div class="min-h-0">
            <div class="mb-3 rounded-md border border-border bg-muted/40 p-2">
              <p class="mb-1 flex items-center gap-1 text-xs text-muted-foreground"><Bot class="size-3.5" aria-hidden="true" /> Agent · pros and cons</p>
              <table class="w-full text-xs">
                <thead>
                  <tr class="text-left text-muted-foreground">
                    <th class="w-8 pb-1"><span class="sr-only">Option</span></th>
                    <th class="pb-1 font-normal">Pros</th>
                    <th class="pb-1 font-normal">Cons</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="r in q.explore" :key="r.option" class="border-t border-border align-top">
                    <td class="py-1.5 font-medium">{{ r.option }}</td>
                    <td class="py-1.5 pr-3"><ul class="list-disc pl-3"><li v-for="(p, i) in r.pros" :key="i">{{ p }}</li></ul></td>
                    <td class="py-1.5"><ul class="list-disc pl-3"><li v-for="(c, i) in r.cons" :key="i">{{ c }}</li></ul></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </div>
      </Transition>
      <Transition v-bind="ROW_GLIDE">
        <div v-if="q.messages.length" class="grid">
          <div class="min-h-0"><GuideMessageList :messages="q.messages" class="pb-3" /></div>
        </div>
      </Transition>
      <GlideList v-slot="{ item: a }" :items="notes" :item-key="(a) => a.id ?? ''">
        <div class="grid">
          <div class="min-h-0"><GrillStagedNote :text="a.text ?? ''" class="mb-3" @remove="unstage(a)" /></div>
        </div>
      </GlideList>
      <Transition v-bind="ROW_GLIDE">
        <div v-if="busy && replying(grill, q.id)" class="grid" role="status">
          <div class="min-h-0">
            <p class="flex items-center gap-1.5 pb-3 text-xs text-muted-foreground">
              <Loader2 class="size-3.5 animate-spin" aria-hidden="true" /> The agent is replying…
            </p>
          </div>
        </div>
      </Transition>
    </div>

    <div v-if="!finished" class="space-y-2">
      <label :for="`ask-${q.id}`" class="block space-y-0.5">
        <span class="block text-sm font-medium">Ask the agent about this question</span>
        <span class="block text-xs text-muted-foreground">Ask now for an answer right away, or add it to your next send.</span>
      </label>
      <Textarea :id="`ask-${q.id}`" v-model="drafts[q.id]" placeholder="e.g. What breaks if we pick B?" rows="2" @keydown.enter.exact="onEnter($event, addToSend)" />
      <div class="flex flex-wrap items-center gap-2">
        <Button v-if="canExplore" size="sm" variant="outline" :disabled="busy" @click="explore">
          <Columns2 class="size-4" aria-hidden="true" /> <BusyLabel :busy="comparing">Compare pros and cons</BusyLabel>
        </Button>
        <span v-else-if="q.exploring" class="flex items-center gap-1.5 text-xs text-muted-foreground" role="status">
          <Loader2 class="size-3.5 animate-spin" aria-hidden="true" /> Comparing options…
        </span>
        <span class="flex-1" />
        <Button size="sm" variant="ghost" :disabled="!draft" @click="addToSend"><BusyLabel :busy="adding">Add to next send</BusyLabel></Button>
        <Button size="sm" variant="secondary" :disabled="!draft || busy" @click="askNow">
          <MessageCircleQuestion class="size-4" aria-hidden="true" /> <BusyLabel :busy="asking">Ask now</BusyLabel>
        </Button>
      </div>
    </div>
  </section>
</template>
