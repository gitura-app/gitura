<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { ExternalLink, FileCode, FolderOpen, Pencil, Send, X } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Composer, SectionHeading, ShortcutHint } from '@/components/layout'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import type * as model from '@/types/model'
import { nextRevision, parsePRRef, VERDICT_LABELS, type StopVerdict, type UnsavedComment } from '@/lib/agents/guide'
import { serverBuild } from '@/lib/platform/serverBuild'
import GuideMessageList from './GuideMessageList.vue'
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
  /** An unsent message to the agent, kept by the guide while the reviewer looks at other stops. */
  draft?: string
}>()

const emit = defineEmits<{
  /** revision identifies this save, handed back with its failure. */
  (e: 'decide', stopId: string, verdict: StopVerdict, comment: string, revision: number): void
  (e: 'comment', stopId: string, comment: string, revision: number): void
  (e: 'message', body: string, done: (sent: boolean) => void): void
  (e: 'focus', focus: model.GuideFocus): void
  (e: 'pick-folder'): void
  (e: 'update:draft', text: string): void
}>()
// The server build never reads its own disk, so a checkout can be chosen only on the desktop.
const desktop = !serverBuild()

const draft = ref(props.draft ?? '')
watch(draft, (text) => emit('update:draft', text))
// A send from an earlier panel on this stop clears the kept draft when it lands; this box may still show it.
watch(() => props.draft, (now, before) => {
  if (!now && before && draft.value === before) draft.value = ''
})

// Text whose save failed stays on show until it saves. A failed clear shows the note still stored, so it can be cleared again.
const comment = computed(() => props.unsaved?.text || props.stop.comment || '')

const VERDICTS = Object.keys(VERDICT_LABELS) as Exclude<StopVerdict, ''>[]
const chosen = computed(() => VERDICTS.find((v) => v === props.stop.verdict))
// Text in the box becomes the verdict's note; an empty box keeps the saved note, and clicking the chosen verdict clears it.
function decide(v: Exclude<StopVerdict, ''>): void {
  const note = draft.value.trim()
  if (note) {
    emit('decide', props.stop.id, v, note, nextRevision())
    draft.value = ''
    return
  }
  emit('decide', props.stop.id, v === props.stop.verdict ? '' : v, comment.value, nextRevision())
}
const verdictTitle = (v: Exclude<StopVerdict, ''>) =>
  props.verdictsBlocked && v !== 'skip' ? props.verdictsBlocked : `${VERDICT_LABELS[v]}${draft.value.trim() ? ', with the text as its note' : ''}`

const composer = useTemplateRef('composer')
async function editNote(): Promise<void> {
  draft.value = comment.value
  await nextTick()
  composer.value?.$el.querySelector('textarea')?.focus()
}

const sending = ref(false)
function send(): void {
  if (!props.agent || !draft.value.trim() || sending.value) return
  sending.value = true
  const body = draft.value
  emit('message', body, (sent) => {
    sending.value = false
    if (sent && draft.value === body) draft.value = ''
  })
}

// A new message scrolls into view, and again once it has glided open; opening the stop starts at its notes.
const scroller = useTemplateRef('scroller')
let pin = false
watch(() => props.messages.length, async () => {
  pin = true
  await nextTick()
  if (scroller.value) scroller.value.scrollTop = scroller.value.scrollHeight
})
function pinBottom(e: TransitionEvent): void {
  if (!pin || e.propertyName !== 'grid-template-rows' || !scroller.value) return
  pin = false
  scroller.value.scrollTo({ top: scroller.value.scrollHeight, behavior: reducedMotion() ? 'auto' : 'smooth' })
}

const lines = (f: model.GuideFocus) => (f.start_line ? `:${f.start_line}${f.end_line && f.end_line !== f.start_line ? `–${f.end_line}` : ''}` : '')
const prURL = computed(() => {
  const pr = parsePRRef(props.stop.pr ?? '')
  return pr ? `https://github.com/${pr.owner}/${pr.repo}/pull/${pr.number}` : undefined
})
const target = computed(() => props.stop.pr || props.localPath || props.stop.local?.repo || props.stop.local?.path || '')
</script>

<template>
  <div class="flex h-full flex-col text-sm animate-in fade-in-0">
    <div ref="scroller" class="flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-4 pt-4" @transitionend="pinBottom">
      <header class="space-y-1.5">
        <div class="flex items-center gap-2">
          <GuideVerdictIcon :verdict="stop.verdict" />
          <h2 class="min-w-0 flex-1 text-base font-semibold leading-tight">{{ stop.title }}</h2>
          <GuideRiskBadge :risk="stop.risk" />
        </div>
        <div class="flex items-center gap-1 text-xs text-muted-foreground">
          <span v-if="stop.group" class="shrink-0">{{ stop.group }} ·</span>
          <a v-if="stop.pr" :href="prURL" target="_blank" rel="noopener noreferrer" class="flex min-w-0 items-center gap-1 font-mono hover:text-foreground">
            <span class="truncate">{{ target }}</span><ExternalLink class="size-3 shrink-0" aria-hidden="true" />
          </a>
          <template v-else>
            <span class="min-w-0 truncate font-mono" :title="target">{{ target }}</span>
            <span class="shrink-0">({{ stop.local?.base === 'HEAD' ? 'uncommitted' : 'branch changes' }})</span>
            <Button v-if="desktop" variant="ghost" size="2xs" class="ml-auto gap-1 px-1.5" @click="emit('pick-folder')">
              <FolderOpen class="size-3.5" /> {{ localPath ? 'Change' : 'Choose folder' }}
            </Button>
          </template>
        </div>
      </header>

      <PlainMarkdownBody v-if="stop.notes_md" :content="stop.notes_md" />

      <section v-if="stop.questions?.length">
        <SectionHeading class="mb-1.5">What to check</SectionHeading>
        <ul class="list-disc space-y-1 pl-5">
          <li v-for="(q, i) in stop.questions" :key="i">{{ q }}</li>
        </ul>
      </section>

      <section v-if="stop.focus?.length">
        <SectionHeading class="mb-1.5">Where to look</SectionHeading>
        <ul class="space-y-0.5">
          <li v-for="(f, i) in stop.focus" :key="i">
            <button
              type="button"
              class="flex w-full min-w-0 items-center gap-1.5 rounded px-1.5 py-1 text-left font-mono text-xs hover:bg-accent"
              :title="`Show ${f.path}${lines(f)}`"
              @click="emit('focus', f)"
            >
              <FileCode class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
              <span class="truncate">{{ f.path }}</span><span class="shrink-0 text-warning">{{ lines(f) }}</span>
            </button>
          </li>
        </ul>
      </section>

      <Transition v-bind="collapse">
        <div v-if="messages.length" :class="collapsible">
          <section class="min-h-0">
            <SectionHeading class="mb-1.5">Conversation</SectionHeading>
            <GuideMessageList :messages="messages" />
          </section>
        </div>
      </Transition>

      <Composer ref="composer" class="-mx-4 px-4">
        <Transition v-bind="collapse">
          <div v-if="stop.verdict || comment" :class="collapsible">
            <div class="min-h-0">
              <div class="flex items-start gap-1.5 rounded-md bg-muted px-2 py-1.5 text-xs">
                <p class="line-clamp-3 min-w-0 flex-1 leading-4" :title="comment">
                  <GuideVerdictIcon :verdict="stop.verdict" class="mr-1 align-[-3px]" /><span class="mr-1.5 font-medium">{{ chosen ? VERDICT_LABELS[chosen] : 'No verdict' }}</span><span class="text-muted-foreground">{{ comment }}</span>
                </p>
                <template v-if="comment">
                  <Button v-if="!draft.trim()" variant="ghost" size="icon-2xs" class="-my-1 text-muted-foreground" aria-label="Edit note" title="Edit note" @click="editNote">
                    <Pencil class="size-3.5" />
                  </Button>
                  <Button variant="ghost" size="icon-2xs" class="-my-1 text-muted-foreground" aria-label="Clear note" title="Clear note" @click="emit('comment', stop.id, '', nextRevision())">
                    <X class="size-3.5" />
                  </Button>
                </template>
              </div>
            </div>
          </div>
        </Transition>
        <Textarea
          v-model="draft"
          rows="2"
          class="max-h-48"
          :placeholder="agent ? 'Ask the agent, or note your verdict…' : 'Note for your verdict…'"
          :aria-label="agent ? 'Message to the agent' : 'Note for your verdict'"
          @keydown.ctrl.enter.prevent="send"
        />
        <template #start>
          <Button v-if="agent" size="sm" :disabled="!draft.trim() || sending" title="Ask the agent (Ctrl+Enter)" @click="send">
            <Send class="size-4" aria-hidden="true" /><BusyLabel :busy="sending">Ask</BusyLabel>
          </Button>
          <ShortcutHint v-if="agent" keys="Ctrl+Enter" class="max-md:hidden">to ask</ShortcutHint>
        </template>
        <template #end>
          <div class="flex gap-2" role="group" aria-label="Verdict">
            <Button
              v-for="v in VERDICTS"
              :key="v"
              variant="outline"
              size="icon-sm"
              :class="stop.verdict === v && 'border-primary bg-primary/10'"
              :aria-label="VERDICT_LABELS[v]"
              :aria-pressed="stop.verdict === v"
              :disabled="!!verdictsBlocked && v !== 'skip'"
              :title="verdictTitle(v)"
              @click="decide(v)"
            >
              <GuideVerdictIcon :verdict="v" />
            </Button>
          </div>
        </template>
      </Composer>
    </div>
  </div>
</template>
