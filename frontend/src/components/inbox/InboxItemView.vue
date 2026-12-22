<script setup lang="ts">
import { computed, reactive } from 'vue'
import { CircleCheck, ExternalLink } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import { Composer, SectionHeading } from '@/components/layout'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import type * as model from '@/types/model'
import { age, awaitingCommand, lastCommandError, replyStatus, sourceHue } from '@/lib/agents/inbox'
import InboxSourceChip from './InboxSourceChip.vue'
import InboxHistory from './InboxHistory.vue'
import InboxReplyCommand from './InboxReplyCommand.vue'
import { formatDateTime } from '@/lib/time'

/** One inbox item in the reading pane: its body in full, links, history, and the response composer at its end. */
const props = defineProps<{
  item: model.InboxItem
  /** The response, dismissal or stop being sent: "" for a reply, an action id, "dismiss" or "stop". */
  sending: string | null
}>()
const emit = defineEmits<{
  (e: 'respond', actionId: string, text: string): void
  (e: 'dismiss'): void
  (e: 'stop'): void
  (e: 'filter', source: string): void
}>()

// Drafts outlive switching items, so a half-written reply is still there on coming back.
const drafts = reactive<Record<string, string>>({})
const draft = computed({
  get: () => drafts[props.item.id] ?? '',
  set: (v: string) => (drafts[props.item.id] = v),
})

const VARIANT = { primary: 'default', danger: 'destructive', default: 'outline' } as const
const variant = (style?: string) => VARIANT[(style ?? 'default') as keyof typeof VARIANT] ?? 'outline'

const failure = computed(() => lastCommandError(props.item))
const waiting = computed(() => awaitingCommand(props.item))
const busy = computed(() => props.sending !== null)

function respond(actionId: string): void {
  if (busy.value) return
  emit('respond', actionId, props.item.allow_reply ? draft.value.trim() : '')
}

/** The parent calls this once a response went through, so the draft it carried is gone. */
function clearDraft(id: string): void {
  delete drafts[id]
}
defineExpose({ clearDraft })

function onKeydown(e: KeyboardEvent): void {
  if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && draft.value.trim()) {
    e.preventDefault()
    respond('')
  }
}
</script>

<template>
  <article class="flex min-h-0 flex-col" :aria-label="item.title">
    <div data-vim-pane class="min-h-0 flex-1 overflow-y-auto">
      <div class="mx-auto max-w-3xl px-6 py-5 max-md:px-4">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          <InboxSourceChip :source="item.source" :hue="sourceHue(item.source)" @pick="emit('filter', item.source)" />
          <time :datetime="item.created_at" :title="formatDateTime(item.created_at)">{{ age(item.created_at) }}</time>
          <span v-if="item.repo" class="max-w-full truncate" :title="item.repo">{{ item.repo }}</span>
        </div>
        <h1 class="mt-1 text-lg font-semibold break-words">{{ item.title }}</h1>
        <div v-if="item.links.length || item.session?.url" class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm">
          <a
            v-for="l in item.links"
            :key="l.url"
            :href="l.url"
            :title="l.url"
            class="inline-flex items-center gap-1 text-primary underline-offset-4 hover:underline"
          >{{ l.label }}<ExternalLink class="size-3" aria-hidden="true" /></a>
          <a
            v-if="item.session?.url"
            :href="item.session.url"
            :title="item.session.url"
            class="inline-flex items-center gap-1 text-primary underline-offset-4 hover:underline"
          >Open session<ExternalLink class="size-3" aria-hidden="true" /></a>
        </div>
        <PlainMarkdownBody v-if="item.body_md" class="mt-4" :content="item.body_md" />
        <div class="mt-8 space-y-4 border-t border-border pt-4">
          <section aria-labelledby="inbox-history">
            <SectionHeading id="inbox-history" as="h2" class="mb-2">History</SectionHeading>
            <InboxHistory :events="item.events" />
          </section>
          <InboxReplyCommand :item="item" />
        </div>
        <div v-if="item.status === 'done'" class="mt-6 flex items-center gap-2 text-sm text-muted-foreground animate-in fade-in-0 animation-duration-base">
          <CircleCheck class="size-4" aria-hidden="true" />
          This item is done.
        </div>
        <div v-if="item.status !== 'done' && item.actions.length" class="mt-6 flex flex-wrap gap-2">
          <Button
            v-for="a in item.actions"
            :key="a.id"
            size="sm"
            :variant="variant(a.style)"
            :title="a.message || undefined"
            :disabled="busy"
            @click="respond(a.id)"
          ><BusyLabel :busy="sending === a.id">{{ a.label }}</BusyLabel></Button>
        </div>
        <Composer v-if="item.status !== 'done'" class="-mx-6 mt-6 px-6 max-md:-mx-4 max-md:px-4">
          <p
            v-if="failure"
            role="alert"
            class="rounded-md bg-destructive/10 px-2 py-1.5 text-xs text-destructive animate-in fade-in-0 slide-in-from-bottom-1 animation-duration-base"
          >The reply command failed, so the agent didn’t get your response. Its error is in the history.</p>
          <div v-else-if="waiting && item.reply_host" class="flex items-center gap-2">
            <p role="status" class="min-w-0 flex-1 text-xs text-muted-foreground">{{ replyStatus(item) }}</p>
            <Button v-if="item.reply_state !== 'stopping'" size="xs" variant="outline" :disabled="busy" @click="emit('stop')">
              <BusyLabel :busy="sending === 'stop'">Stop</BusyLabel>
            </Button>
          </div>
          <p v-else-if="waiting" role="status" class="text-xs text-muted-foreground">Running the reply command…</p>
          <p v-else-if="item.status === 'actioned'" class="text-xs text-muted-foreground">Sent to the agent. You can still send another response.</p>
          <Textarea
            v-if="item.allow_reply"
            v-model="draft"
            rows="2"
            class="max-h-60"
            placeholder="e.g. Send it, but drop the last paragraph"
            aria-label="Reply to the agent"
            :disabled="busy"
            @keydown="onKeydown"
          />
          <template #start>
            <Button size="sm" variant="ghost" class="text-muted-foreground" :disabled="busy" @click="emit('dismiss')">
              <BusyLabel :busy="sending === 'dismiss'">Dismiss</BusyLabel>
            </Button>
          </template>
          <template #end>
            <Button
              v-if="item.allow_reply"
              size="sm"
              variant="secondary"
              :disabled="busy || !draft.trim()"
              title="Send your reply (Ctrl+Enter)"
              @click="respond('')"
            ><BusyLabel :busy="sending === ''">Reply</BusyLabel></Button>
          </template>
        </Composer>
      </div>
    </div>
  </article>
</template>
