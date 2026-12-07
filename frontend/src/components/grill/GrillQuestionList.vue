<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { BookOpen, Check, CheckCircle2, ChevronRight, CircleDot, Clock, MessageSquare, RotateCcw, X } from '@lucide/vue'
import { ScrollArea } from '@/components/ui/scroll-area'
import CountUp from '@/components/motion/CountUp.vue'
import { collapse, collapsible, scaleIn } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import { DiscardGrillQuestion } from '@/bindings/gitura/internal/app/app'
import type * as model from '@/bindings/gitura/internal/model'
import { LEVELS, answerLabel, isOpen, level, preview, rounds, sortQuestions, stagedFor } from '@/lib/grill'
import { act } from './act'

const props = defineProps<{ grill: model.GrillSession; selectedId: string }>()
const emit = defineEmits<{ (e: 'select', id: string): void }>()

const STATUS_ICON = { open: CircleDot, answered: CheckCircle2, deferred: Clock, reopened: RotateCcw } as const
const statusIcon = (q: model.GrillQuestion) => STATUS_ICON[q.status as keyof typeof STATUS_ICON] ?? CircleDot

const sorted = computed(() => sortQuestions(props.grill.questions))
const roundList = computed(() => rounds(props.grill.questions))
const currentRound = computed(() => roundList.value[0])
// Rounds the user opened or closed against their default: the current round and any with open questions are open.
const toggled = ref(new Set<number>())
const termsOpen = ref(false)

const inRound = (r: number) => sorted.value.filter((q) => q.round === r)
const openIn = (r: number) => inRound(r).filter(isOpen).length
const roundShown = (r: number) => r === currentRound.value || (openIn(r) > 0) !== toggled.value.has(r)
function toggleRound(r: number) {
  if (!toggled.value.delete(r)) toggled.value.add(r)
}

// A round that arrives while the page is open rises in, and a row whose recommendation the agent updates rings once.
const risingRound = ref(0)
const ringing = ref(new Set<string>())
watch(currentRound, (r, before) => {
  if (before === undefined || r <= before || reducedMotion()) return
  risingRound.value = r
  setTimeout(() => {
    if (risingRound.value === r) risingRound.value = 0
  }, 1400)
})
watch(() => props.grill.questions, (qs, before) => {
  if (!before || reducedMotion()) return
  const was = new Map(before.map((q) => [q.id, q.updated]))
  for (const q of qs) if (q.updated && was.get(q.id) === false) ringing.value.add(q.id)
})

const discard = (q: model.GrillQuestion) => act(() => DiscardGrillQuestion(props.grill.id, q.id), 'discard the changes')
</script>

<template>
  <nav data-vim-pane class="flex w-80 shrink-0 flex-col border-r border-border" aria-label="Questions">
    <ScrollArea class="min-h-0 flex-1">
      <section v-for="r in roundList" :key="r" class="py-1" :aria-label="`Round ${r}`">
        <button
          type="button"
          class="flex w-full items-center gap-1 px-3 py-1.5 text-xs text-muted-foreground enabled:hover:text-foreground"
          :class="r === risingRound && 'wow-rise'"
          :disabled="r === currentRound"
          :aria-expanded="roundShown(r)"
          @click="toggleRound(r)"
        >
          <ChevronRight v-if="r !== currentRound" class="size-3.5 transition-transform duration-fast" :class="roundShown(r) && 'rotate-90'" aria-hidden="true" />
          Round {{ r }}
          <span v-if="openIn(r) || r === currentRound" class="ml-auto"><CountUp :value="openIn(r)" /> open</span>
          <span v-else class="ml-auto"><CountUp :value="inRound(r).filter((q) => q.status === 'answered').length" /> answered</span>
        </button>
        <Transition v-bind="collapse">
          <div v-if="roundShown(r)" :class="collapsible">
            <ol class="min-h-0">
              <li
                v-for="(q, i) in inRound(r)"
                :key="q.id"
                class="relative flex gap-2.5 border-l-2 px-3 py-2.5 transition-[background-color] duration-fast hover:bg-muted/60 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:focus-visible]:ring-inset"
                :class="[q.id === selectedId ? 'border-primary bg-muted' : 'border-transparent', r === risingRound && 'wow-rise', ringing.has(q.id) && 'z-10 wow-ring']"
                :style="r === risingRound ? { '--i': i + 1 } : undefined"
                @animationend.self="$event.animationName === 'wow-ring' && ringing.delete(q.id)"
              >
                <component :is="statusIcon(q)" class="mt-0.5 size-4 shrink-0" :class="q.status === 'answered' ? 'text-emerald-600' : 'text-muted-foreground'" aria-hidden="true" />
                <div class="min-w-0 flex-1 space-y-0.5">
                  <div class="flex items-baseline gap-2">
                    <!-- Its ::before covers the whole row, so the row selects the question while the discard button stays its own. -->
                    <button
                      type="button"
                      data-vim-item
                      class="min-w-0 flex-1 truncate text-left text-sm font-medium outline-none before:absolute before:inset-0"
                      :class="q.status === 'deferred' && 'font-normal text-muted-foreground'"
                      :aria-current="q.id === selectedId ? 'true' : undefined"
                      @click="emit('select', q.id)"
                    >{{ q.title }}</button>
                    <span
                      v-if="level(q) === 'careful' || level(q) === 'yours'"
                      class="shrink-0 text-[11px]"
                      :class="level(q) === 'careful' ? 'text-amber-600 dark:text-amber-400' : 'text-sky-600 dark:text-sky-400'"
                      :title="LEVELS[level(q)].help"
                    >{{ LEVELS[level(q)].label }}</span>
                  </div>
                  <p class="line-clamp-2 text-xs text-muted-foreground">{{ preview(q) }}</p>
                  <p class="flex flex-wrap items-center gap-x-3 pt-0.5 text-[11px] text-muted-foreground empty:hidden">
                    <span v-if="q.answer" class="flex min-w-0 items-center gap-1"><Check class="size-3 shrink-0 text-emerald-600" aria-hidden="true" /><span class="truncate">{{ answerLabel(q) }}</span></span>
                    <span v-else-if="q.status === 'deferred'">Deferred</span>
                    <span v-if="q.messages.length" class="flex items-center gap-1" :aria-label="`${q.messages.length} ${q.messages.length === 1 ? 'message' : 'messages'}`"><MessageSquare class="size-3" aria-hidden="true" /> {{ q.messages.length }}</span>
                    <Transition v-bind="scaleIn"><span v-if="q.updated" class="text-sky-600 dark:text-sky-400">Recommendation updated</span></Transition>
                    <Transition v-bind="scaleIn">
                      <span v-if="stagedFor(grill.staged, q.id).length" class="flex items-center gap-1 text-primary">
                        Ready to send
                        <button type="button" class="relative z-10 rounded hover:bg-primary/15" :aria-label="`Discard the changes to ${q.title}`" title="Discard" @click="discard(q)">
                          <X class="size-3" />
                        </button>
                      </span>
                    </Transition>
                  </p>
                </div>
              </li>
            </ol>
          </div>
        </Transition>
      </section>
    </ScrollArea>
    <div v-if="grill.terms.length" class="border-t border-border">
      <button
        type="button"
        class="flex w-full items-center gap-1.5 px-3 py-2 text-xs text-muted-foreground hover:text-foreground"
        :aria-expanded="termsOpen"
        @click="termsOpen = !termsOpen"
      >
        <BookOpen class="size-3.5" aria-hidden="true" /> Terms <span class="ml-auto">{{ grill.terms.length }}</span>
      </button>
      <Transition v-bind="collapse">
        <div v-if="termsOpen" :class="collapsible">
          <div class="min-h-0">
            <dl class="max-h-48 space-y-2 overflow-auto px-3 pb-3 text-xs">
              <div v-for="t in grill.terms" :key="t.term">
                <dt class="font-medium">{{ t.term }}</dt>
                <dd class="text-muted-foreground">{{ t.def }}<template v-if="t.avoid?.length"> Avoid: {{ t.avoid.join(', ') }}.</template></dd>
              </div>
            </dl>
          </div>
        </div>
      </Transition>
    </div>
  </nav>
</template>
