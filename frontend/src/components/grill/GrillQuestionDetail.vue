<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { Check, Clock, PenLine } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import { StageGrillAction, UnstageGrillAction } from '@/bindings/gitura/internal/app/app'
import { GrillAction, GrillAnswer } from '@/bindings/gitura/internal/model'
import type * as model from '@/bindings/gitura/internal/model'
import { LEVELS, deferShown, isRec, level, ownText, pickAnswer, picked, shownAnswer, stagedFor } from '@/lib/grill'
import GrillDiscussion from './GrillDiscussion.vue'
import { act } from './act'

const props = defineProps<{ grill: model.GrillSession; question: model.GrillQuestion; busy: boolean }>()

// Good ratings stay gray so the mixed and poor ones are what the eye finds.
const RATING_CLASS: Record<string, string> = {
  good: 'text-muted-foreground',
  mixed: 'bg-amber-500/15 text-amber-700 dark:text-amber-300',
  poor: 'bg-red-500/15 text-red-700 dark:text-red-300',
}
const LEVEL_CLASS = { careful: 'text-amber-600 dark:text-amber-400', yours: 'text-sky-600 dark:text-sky-400', check: '', skim: '' }

const finished = computed(() => props.grill.status === 'finished')
const q = computed(() => props.question)
const lvl = computed(() => level(q.value))
const keys = computed(() => picked(q.value, props.grill.staged))
const own = computed(() => ownText(q.value, props.grill.staged))
const deferred = computed(() => deferShown(q.value, props.grill.staged))
const acceptedText = computed(() => !q.value.options?.length && shownAnswer(q.value, props.grill.staged)?.kind === 'accept')

const ownOpen = ref(false)
const ownDraft = reactive<Record<string, string>>({})
watch(() => q.value.id, () => (ownOpen.value = false))

const stage = (action: GrillAction) => act(() => StageGrillAction(props.grill.id, action), 'save your answer')
const answer = (a: GrillAnswer) => stage(new GrillAction({ type: 'answer', question_id: q.value.id, answer: a }))

async function pick(key: string) {
  const a = pickAnswer(q.value, props.grill.staged, key)
  if (a) return answer(a)
  // The last option of a multi question was unpicked: take back the staged answer.
  const id = stagedFor(props.grill.staged, q.value.id).find((s) => s.type === 'answer')?.id
  if (id) await act(() => UnstageGrillAction(props.grill.id, id), 'change your answer')
}

async function useOwn() {
  const text = ownDraft[q.value.id]?.trim()
  if (!text) return
  if (await answer(new GrillAnswer({ kind: 'text', text }))) {
    ownDraft[q.value.id] = ''
    ownOpen.value = false
  }
}

const row = 'flex w-full items-start gap-3 px-3 py-2.5 text-left transition-[background-color] duration-fast enabled:hover:bg-muted/50'
const mark = (on: boolean, dashed = false) =>
  on ? 'border-primary bg-primary text-primary-foreground' : dashed ? 'border-dashed border-border text-muted-foreground' : 'border-border'
</script>

<template>
  <article class="mx-auto max-w-2xl space-y-6 px-8 py-6">
    <header class="space-y-1">
      <p class="flex items-center gap-2 text-xs text-muted-foreground">
        <span class="font-mono">{{ q.id.toUpperCase() }}</span>
        <span :class="LEVEL_CLASS[lvl]" :title="LEVELS[lvl].help">{{ LEVELS[lvl].label }}</span>
        <span v-if="q.level_reason">· {{ q.level_reason }}</span>
        <span v-if="q.updated" class="ml-auto text-sky-600 dark:text-sky-400">Recommendation updated</span>
      </p>
      <h2 class="text-lg font-semibold">{{ q.title }}</h2>
      <p v-if="q.body || q.multi" class="text-sm text-muted-foreground">{{ q.body }}<template v-if="q.multi"> Pick one or more.</template></p>
    </header>

    <div class="divide-y divide-border overflow-hidden rounded-md border border-border" role="group" :aria-label="`Answers to ${q.title}`">
      <button
        v-for="o in q.options ?? []"
        :key="o.key"
        type="button"
        :class="[row, keys.includes(o.key) && 'bg-primary/5']"
        :disabled="finished"
        :aria-pressed="keys.includes(o.key)"
        @click="pick(o.key)"
      >
        <Checkbox v-if="q.multi" :model-value="keys.includes(o.key)" class="pointer-events-none mt-0.5" tabindex="-1" aria-hidden="true" />
        <span v-else class="grid size-5 shrink-0 place-items-center rounded-full border text-xs font-medium" :class="keys.includes(o.key) ? mark(true) : isRec(q, o.key) ? 'border-primary text-primary' : mark(false)">
          {{ o.key }}
        </span>
        <span class="min-w-0 flex-1 space-y-0.5">
          <span class="block text-sm">
            {{ o.text }}
            <span v-if="isRec(q, o.key)" class="ml-1 text-xs text-primary">{{ lvl === 'yours' ? 'My lean' : 'Recommended' }}</span>
          </span>
          <span v-if="o.detail" class="block text-xs text-muted-foreground">{{ o.detail }}</span>
        </span>
        <span v-if="lvl !== 'yours' && o.ratings" class="flex shrink-0 gap-1">
          <template v-for="ax in grill.axes" :key="ax.key">
            <span
              v-if="o.ratings[ax.key] && o.ratings[ax.key] !== 'na'"
              class="rounded px-1.5 py-0.5 text-[11px]"
              :class="RATING_CLASS[o.ratings[ax.key] ?? '']"
              :title="`${ax.name}: ${o.ratings[ax.key]}`"
            >{{ ax.name }}</span>
          </template>
        </span>
      </button>

      <button v-if="!q.options?.length && q.rec.text" type="button" :class="[row, acceptedText && 'bg-primary/5']" :disabled="finished" :aria-pressed="acceptedText" @click="answer(new GrillAnswer({ kind: 'accept' }))">
        <span class="grid size-5 shrink-0 place-items-center rounded-full border text-xs" :class="acceptedText ? mark(true) : 'border-primary text-primary'"><Check class="size-3" aria-hidden="true" /></span>
        <span class="min-w-0 flex-1 text-sm">
          {{ q.rec.text }}
          <span class="ml-1 text-xs text-primary">{{ lvl === 'yours' ? 'My lean' : 'Recommended' }}</span>
        </span>
      </button>

      <div v-if="!finished" :class="own && 'bg-primary/5'">
        <button type="button" :class="row" :aria-expanded="ownOpen" @click="ownOpen = !ownOpen">
          <span class="grid size-5 shrink-0 place-items-center rounded-full border" :class="mark(!!own, true)"><PenLine class="size-3" aria-hidden="true" /></span>
          <span class="min-w-0 flex-1 space-y-0.5">
            <span class="block text-sm">Write my own answer</span>
            <span class="block text-xs text-muted-foreground">{{ own ? `“${own}”` : 'None of these fit, or you want a mix.' }}</span>
          </span>
        </button>
        <div v-if="ownOpen" class="space-y-2 px-3 pb-3 pl-11">
          <Textarea
            v-model="ownDraft[q.id]"
            aria-label="Your answer"
            placeholder="e.g. Web app first, native once we have 1,000 users"
            rows="2"
            @keydown.enter.exact.prevent="useOwn"
          />
          <Button v-if="ownDraft[q.id]?.trim()" size="sm" variant="secondary" @click="useOwn">Use this answer</Button>
        </div>
      </div>
      <button
        v-if="!finished"
        type="button"
        :class="[row, deferred && 'bg-primary/5']"
        :aria-pressed="deferred"
        @click="stage(new GrillAction({ type: 'defer', question_id: q.id }))"
      >
        <span class="grid size-5 shrink-0 place-items-center rounded-full border" :class="mark(deferred, true)"><Clock class="size-3" aria-hidden="true" /></span>
        <span class="min-w-0 flex-1 space-y-0.5">
          <span class="block text-sm">Decide later</span>
          <span class="block text-xs text-muted-foreground">Skip it for now. It stays in the list until you answer it.</span>
        </span>
      </button>
    </div>

    <p class="whitespace-pre-wrap border-l-2 border-primary/40 pl-3 text-sm text-muted-foreground">{{ q.rec.why }}</p>

    <GrillDiscussion :grill="grill" :question="q" :busy="busy" />
  </article>
</template>
