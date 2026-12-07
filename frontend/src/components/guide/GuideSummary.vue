<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CheckCheck, ExternalLink, Send } from '@lucide/vue'
import { Browser } from '@wailsio/runtime'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Textarea } from '@/components/ui/textarea'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import Reveal from '@/components/motion/Reveal.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import type * as model from '@/bindings/gitura/internal/model'
import { GuideEffectiveVerdict } from '@/bindings/gitura/internal/app/app'
import { effectiveVerdict, isPublished, learnEffectiveVerdict, publishChoices, type SummaryChoice } from '@/lib/guide'
import { errorMessage } from '@/lib/utils'
import GuideStopTable from './GuideStopTable.vue'

const props = withDefaults(defineProps<{ review: model.GuideReview; busy: boolean; kept?: Map<string, SummaryChoice> }>(), {
  kept: () => new Map(),
})
const emit = defineEmits<{
  (e: 'select', index: number): void
  (e: 'finish'): void
  (e: 'publish', choices: model.GuidePublishChoice[]): void
}>()

const REVIEW_LABELS: Record<string, string> = { APPROVE: 'Approve', COMMENT: 'Comment', REQUEST_CHANGES: 'Request changes' }

// Rebuilt when the verdicts or comments change: a body the reviewer edited is kept, one they didn't follows the stops.
// A PR already posted on is left out, so it can't get a second review.
const choices = ref<(model.GuidePublishChoice & { post: boolean })[]>([])
const keyOf = (pr: string) => pr.toLowerCase()
watch(
  () => publishChoices(props.review.stops).filter((c) => !isPublished(c.pr, props.review.published)),
  (next) => {
    choices.value = next.map((c) => {
      const prev = props.kept.get(keyOf(c.pr))
      const edited = prev && prev.body !== prev.generated
      const choice = { ...c, body: edited ? prev.body : c.body, post: prev?.post ?? false }
      props.kept.set(keyOf(c.pr), { body: choice.body, generated: c.body, post: choice.post })
      return choice
    })
  },
  { immediate: true, deep: true },
)
watch(
  choices,
  (list) => {
    for (const c of list) {
      const k = props.kept.get(keyOf(c.pr))
      if (k) Object.assign(k, { body: c.body, post: c.post })
    }
  },
  { deep: true },
)
const asked = new Set<string>()
// Lookups that failed, by key, with why; a retry asks again.
const lookupErrors = ref(new Map<string, string>())
const lookupKey = (pr: string, verdict: string) => `${pr.toLowerCase()} ${verdict}`
function ask(pr: string, verdict: string): void {
  const key = lookupKey(pr, verdict)
  if (effectiveVerdict(pr, verdict) || asked.has(key)) return
  asked.add(key)
  lookupErrors.value.delete(key)
  // Unlearned, the post carries no effective action and the backend refuses it if GitHub would receive another.
  GuideEffectiveVerdict(pr, verdict).then(
    (action) => learnEffectiveVerdict(pr, verdict, action),
    (err) => {
      asked.delete(key)
      lookupErrors.value.set(key, errorMessage(err))
    },
  )
}
watch(
  () => choices.value.map((c) => [c.pr, c.verdict] as const),
  (list) => list.forEach(([pr, verdict]) => ask(pr, verdict)),
  { immediate: true },
)
// What GitHub receives: on the reviewer's own PR an approval or change request goes as a comment.
const shown = (c: model.GuidePublishChoice) => effectiveVerdict(c.pr, c.verdict) ?? c.verdict
const toPost = computed(() => choices.value.filter((c) => c.post))
const blocked = computed(() => toPost.value.find((c) => shown(c) !== 'APPROVE' && !c.body.trim()))
function publish(): void {
  emit('publish', toPost.value.map(({ post: _, ...c }) => ({ ...c, effective: effectiveVerdict(c.pr, c.verdict) })))
}
const undecided = computed(() => props.review.stops.filter((s) => !s.verdict).length)
</script>

<template>
  <div class="mx-auto flex max-w-3xl flex-col gap-6 p-6">
    <header>
      <h2 class="text-lg font-semibold">Summary</h2>
      <p class="text-sm text-muted-foreground">
        {{ review.stops.length - undecided }} of {{ review.stops.length }} stops reviewed<template v-if="review.status === 'finished'"> · finished</template>
      </p>
    </header>

    <GuideStopTable :stops="review.stops" @select="emit('select', $event)" />

    <PlainMarkdownBody v-if="review.outro_md" :content="review.outro_md" class="rounded-md border border-border p-4" />

    <section v-if="choices.length" class="space-y-3">
      <h3 class="text-sm font-medium">Post verdicts to GitHub</h3>
      <p class="text-xs text-muted-foreground">Each ticked PR gets one review with its strongest verdict and your stop comments. Inline comments you submitted from the diff are already on GitHub.</p>
      <div v-for="c in choices" :key="c.pr" class="space-y-2 rounded-md border border-border p-3">
        <label class="flex items-center gap-2 text-sm">
          <Checkbox v-model="c.post" :aria-label="`Post a review on ${c.pr}`" />
          <span class="font-mono">{{ c.pr }}</span>
          <span class="text-muted-foreground">· {{ REVIEW_LABELS[shown(c)] }}</span>
        </label>
        <Transition v-bind="collapse">
          <div v-if="shown(c) !== c.verdict" :class="collapsible">
            <p class="min-h-0 text-xs text-muted-foreground">{{ REVIEW_LABELS[shown(c)] }} — GitHub doesn't let you approve or request changes on your own PR</p>
          </div>
        </Transition>
        <Transition v-bind="collapse">
          <div v-if="lookupErrors.has(lookupKey(c.pr, c.verdict))" :class="collapsible">
            <p class="flex min-h-0 items-center gap-2 text-xs text-destructive">
              Could not check what GitHub would receive: {{ lookupErrors.get(lookupKey(c.pr, c.verdict)) }}
              <Button variant="outline" size="sm" class="h-6 px-2 text-xs" @click="ask(c.pr, c.verdict)">Retry</Button>
            </p>
          </div>
        </Transition>
        <Transition v-bind="collapse">
          <div v-if="c.post" :class="collapsible">
            <div class="min-h-0"><Textarea v-model="c.body" rows="3" :aria-label="`Review comment for ${c.pr}`" placeholder="Review comment" /></div>
          </div>
        </Transition>
      </div>
      <Transition v-bind="collapse">
        <div v-if="blocked" :class="collapsible">
          <p class="min-h-0 text-xs text-destructive">{{ blocked.pr }} needs a comment to {{ REVIEW_LABELS[shown(blocked)].toLowerCase() }}.</p>
        </div>
      </Transition>
      <Button size="sm" class="gap-1.5" :disabled="busy || !toPost.length || !!blocked" @click="publish">
        <Send class="size-4" /><BusyLabel :busy="busy">Post {{ toPost.length }} review{{ toPost.length === 1 ? '' : 's' }}</BusyLabel>
      </Button>
    </section>

    <Reveal axis="y" :open="review.published.length > 0" :class="!review.published.length && '-mt-6'">
      <section class="space-y-1">
        <h3 class="text-sm font-medium">Posted</h3>
        <ul class="space-y-0.5 text-sm">
          <li v-for="url in review.published" :key="url">
            <button type="button" class="flex items-center gap-1 text-sky-600 hover:underline dark:text-sky-400" @click="Browser.OpenURL(url)">
              {{ url.replace('https://github.com/', '') }}<ExternalLink class="size-3" aria-hidden="true" />
            </button>
          </li>
        </ul>
      </section>
    </Reveal>

    <div class="flex items-center gap-3 border-t border-border pt-4">
      <Button :disabled="busy || review.status === 'finished'" class="gap-1.5" @click="emit('finish')">
        <CheckCheck class="size-4" />{{ review.status === 'finished' ? 'Finished' : 'Finish review' }}
      </Button>
      <p class="text-xs text-muted-foreground">
        {{ review.agent ? 'Finishing hands your verdicts to the agent.' : 'Finishing marks this review done; you can still change verdicts.' }}
        <template v-if="undecided"> {{ undecided }} stop{{ undecided === 1 ? ' is' : 's are' }} not reviewed yet.</template>
      </p>
    </div>
  </div>
</template>
