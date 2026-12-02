<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Bot, ExternalLink, FileCode, FolderOpen, Send, User } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import type * as model from '@/bindings/gitura/internal/model'
import { nextRevision, VERDICT_LABELS, type StopVerdict, type UnsavedComment } from '@/lib/guide'
import GuideRiskBadge from './GuideRiskBadge.vue'
import GuideVerdictIcon from './GuideVerdictIcon.vue'

const props = defineProps<{
  stop: model.GuideStop
  /** The reviewer's conversation with the agent on this stop. */
  messages: model.GuideMessage[]
  /** An agent follows the review, so messages reach it. */
  agent: boolean
  /** The checkout a local stop reviews; "" while none is chosen. */
  localPath?: string
  /** Why only Skip can be chosen: the PR's diff on screen isn't known to be current, so a verdict couldn't say what it covers. */
  verdictsBlocked?: string
  /** Comment text whose save failed, shown in place of the saved comment until it saves. */
  unsaved?: UnsavedComment
}>()

const emit = defineEmits<{
  /** revision is the edit the comment text came from, handed back with a failure of this save. */
  (e: 'decide', stopId: string, verdict: StopVerdict, comment: string, revision: number): void
  (e: 'comment', stopId: string, comment: string, revision: number): void
  (e: 'message', body: string, done: (sent: boolean) => void): void
  (e: 'focus', focus: model.GuideFocus): void
  (e: 'open-pr'): void
  (e: 'pick-folder'): void
}>()

const comment = ref('')
// Typed since the last save: a reload then keeps the text, and leaving the stop saves it. A clean field follows
// the saved comment, which another window may have changed.
let dirty = false
// The box's edit revision: a save's failure, which arrives later, restores its text only if the box still holds
// the edit that save sent, not one typed or sent after it.
let revision = nextRevision()
watch(() => props.stop.id, () => {
  comment.value = props.unsaved?.text ?? props.stop.comment ?? ''
  dirty = props.unsaved !== undefined
}, { immediate: true })
watch(() => props.unsaved, (failed) => {
  if (!failed) return
  if (failed.revision === revision) comment.value = failed.text
  // A box remounted on this stop has a new revision, but showing the failed text it still owes that save.
  else if (comment.value !== failed.text) return
  dirty = true
})
watch(() => props.stop.comment, (saved) => {
  // A failed save's text stays until it saves; the store still holds the comment it would have replaced.
  if (!dirty && props.unsaved === undefined) comment.value = saved ?? ''
})
function edited(): void {
  dirty = true
  revision = nextRevision()
}

const VERDICTS = Object.keys(VERDICT_LABELS) as Exclude<StopVerdict, ''>[]
function decide(v: StopVerdict): void {
  dirty = false
  emit('decide', props.stop.id, v === props.stop.verdict ? '' : v, comment.value, revision)
}
function saveComment(): void {
  if (!dirty) return
  dirty = false
  // After a failed save the stop may still hold the optimistic text, yet the store doesn't: send it again.
  if (comment.value !== (props.stop.comment ?? '') || props.unsaved) emit('comment', props.stop.id, comment.value, revision)
}
// A stop-change shortcut can replace the panel while its comment box still has focus, so blur never saves it.
onBeforeUnmount(saveComment)
defineExpose({ flush: saveComment })

const draft = ref('')
const sending = ref(false)
function send(): void {
  if (!draft.value.trim() || sending.value) return
  sending.value = true
  const body = draft.value
  emit('message', body, (sent) => {
    sending.value = false
    if (sent && draft.value === body) draft.value = ''
  })
}

const lines = (f: model.GuideFocus) => (f.start_line ? `:${f.start_line}${f.end_line && f.end_line !== f.start_line ? `–${f.end_line}` : ''}` : '')
const target = computed(() => props.stop.pr || props.localPath || props.stop.local?.repo || props.stop.local?.path || '')
</script>

<template>
  <div class="flex flex-col gap-5 p-4 text-sm">
    <header class="space-y-1.5">
      <div class="flex items-center gap-2">
        <GuideVerdictIcon :verdict="stop.verdict" />
        <h2 class="min-w-0 flex-1 text-base font-semibold leading-tight">{{ stop.title }}</h2>
        <GuideRiskBadge :risk="stop.risk" />
      </div>
      <div class="flex items-center gap-1 text-xs text-muted-foreground">
        <span v-if="stop.group" class="shrink-0">{{ stop.group }} ·</span>
        <button v-if="stop.pr" type="button" class="flex min-w-0 items-center gap-1 font-mono hover:text-foreground" @click="emit('open-pr')">
          <span class="truncate">{{ target }}</span><ExternalLink class="size-3 shrink-0" aria-hidden="true" />
        </button>
        <template v-else>
          <span class="min-w-0 truncate font-mono" :title="target">{{ target }}</span>
          <span class="shrink-0">({{ stop.local?.base === 'HEAD' ? 'uncommitted' : 'branch changes' }})</span>
          <Button variant="ghost" size="sm" class="ml-auto h-6 gap-1 px-1.5 text-xs" @click="emit('pick-folder')">
            <FolderOpen class="size-3.5" /> {{ localPath ? 'Change' : 'Choose folder' }}
          </Button>
        </template>
      </div>
    </header>

    <PlainMarkdownBody v-if="stop.notes_md" :content="stop.notes_md" />

    <section v-if="stop.questions?.length">
      <h3 class="mb-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">What to check</h3>
      <ul class="list-disc space-y-1 pl-5">
        <li v-for="(q, i) in stop.questions" :key="i">{{ q }}</li>
      </ul>
    </section>

    <section v-if="stop.focus?.length">
      <h3 class="mb-1.5 text-xs font-medium uppercase tracking-wide text-muted-foreground">Where to look</h3>
      <ul class="space-y-0.5">
        <li v-for="(f, i) in stop.focus" :key="i">
          <button
            type="button"
            class="flex w-full min-w-0 items-center gap-1.5 rounded px-1.5 py-1 text-left font-mono text-xs hover:bg-accent"
            :title="`Show ${f.path}${lines(f)}`"
            @click="emit('focus', f)"
          >
            <FileCode class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="truncate">{{ f.path }}</span><span class="shrink-0 text-amber-600 dark:text-amber-400">{{ lines(f) }}</span>
          </button>
        </li>
      </ul>
    </section>

    <section class="space-y-2">
      <h3 class="text-xs font-medium uppercase tracking-wide text-muted-foreground">Your verdict</h3>
      <div class="grid grid-cols-2 gap-1.5" role="group" aria-label="Verdict">
        <Button
          v-for="v in VERDICTS"
          :key="v"
          variant="outline"
          size="sm"
          class="h-8 justify-start gap-1.5 text-xs"
          :class="stop.verdict === v && 'border-primary bg-primary/10'"
          :aria-pressed="stop.verdict === v"
          :disabled="!!verdictsBlocked && v !== 'skip'"
          :title="verdictsBlocked && v !== 'skip' ? verdictsBlocked : undefined"
          @click="decide(v)"
        >
          <GuideVerdictIcon :verdict="v" />{{ VERDICT_LABELS[v] }}
        </Button>
      </div>
      <Textarea
        v-model="comment"
        rows="3"
        placeholder="Comment for the agent and the review…"
        aria-label="Comment on this stop"
        @update:model-value="edited"
        @blur="saveComment"
      />
    </section>

    <section v-if="agent || messages.length" class="space-y-2">
      <h3 class="text-xs font-medium uppercase tracking-wide text-muted-foreground">{{ agent ? 'Ask the agent' : 'Conversation' }}</h3>
      <ol v-if="messages.length" class="space-y-2">
        <li v-for="m in messages" :key="m.seq" class="rounded-md border border-border p-2" :class="m.author === 'agent' && 'bg-muted/40'">
          <div class="mb-1 flex items-center gap-1 text-xs text-muted-foreground">
            <component :is="m.author === 'agent' ? Bot : User" class="size-3.5" aria-hidden="true" />
            {{ m.author === 'agent' ? 'Agent' : m.imported ? 'Reviewer' : 'You' }}
            <span v-if="m.imported">· from the shared tour</span>
          </div>
          <PlainMarkdownBody :content="m.body" />
        </li>
      </ol>
      <template v-if="agent">
        <Textarea
          v-model="draft"
          rows="2"
          placeholder="Ask why, or what to look at… (Ctrl+Enter to send)"
          aria-label="Message to the agent"
          @keydown.ctrl.enter.prevent="send"
        />
        <Button size="sm" class="h-7 gap-1.5 text-xs" :disabled="!draft.trim() || sending" @click="send">
          <Send class="size-3.5" /><BusyLabel :busy="sending">Send</BusyLabel>
        </Button>
      </template>
    </section>
  </div>
</template>
