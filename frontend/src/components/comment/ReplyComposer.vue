<script lang="ts">
import { errorMessage } from '@/lib/utils'
import { reactive } from 'vue'

// Per thread, shared by every composer showing it (Conversation and Files tabs), so hiding,
// collapsing or switching tabs keeps unsent text and a thread can't be sent twice at once.
const replyDrafts = reactive<Record<number, string>>({})
const sendingThreads = reactive<Record<number, boolean>>({})

/** Puts text in the reply box of thread rootId, after what is written there. */
export function addToReplyDraft(rootId: number, text: string): void {
  replyDrafts[rootId] = [replyDrafts[rootId], text].filter(Boolean).join('\n\n')
}

/** Drops every reply not sent yet, for the next account to sign in. */
export function forgetReplyDrafts(): void {
  for (const id of Object.keys(replyDrafts)) delete replyDrafts[Number(id)]
}
</script>

<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import type * as model from '@/types/model'
import { ReplyToComment } from '@/api/pr'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { crossfade } from '@/components/motion/motion'
import { ShortcutHint } from '@/components/layout'
import { useReviewPR } from '@/composables/useReviewTarget'

const props = defineProps<{
  threadRootId: number
}>()

const emit = defineEmits<{
  (e: 'reply-sent', comment: model.ReviewCommentDTO): void
}>()

const pr = useReviewPR()

const draft = computed({
  get: () => replyDrafts[props.threadRootId] ?? '',
  set: (value: string) => {
    if (value) replyDrafts[props.threadRootId] = value
    else delete replyDrafts[props.threadRootId]
  },
})
const submitting = computed(() => !!sendingThreads[props.threadRootId])
const inlineError = ref('')

async function submit(): Promise<void> {
  if (!draft.value.trim() || submitting.value) return
  const rootId = props.threadRootId
  const sent = draft.value
  sendingThreads[rootId] = true

  try {
    const comment = await ReplyToComment(pr, rootId, sent)
    if (replyDrafts[rootId] === sent) delete replyDrafts[rootId]
    inlineError.value = ''
    emit('reply-sent', comment)
  } catch (err) {
    inlineError.value = errorMessage(err)
  } finally {
    delete sendingThreads[rootId]
  }
}

const box = useTemplateRef<InstanceType<typeof Textarea>>('box')
defineExpose({
  focus: () => {
    const el: unknown = box.value?.$el
    if (el instanceof HTMLElement) el.focus()
  },
})

function handleKeydown(event: KeyboardEvent): void {
  if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
    event.preventDefault()
    submit()
  }
}
</script>

<template>
  <div class="space-y-2">
    <Textarea
      ref="box"
      v-model="draft"
      placeholder="Write a reply…"
      rows="3"
      class="resize-none "
      :disabled="submitting"
      @keydown="handleKeydown"
    />

    <div class="flex flex-wrap items-center gap-2">
      <slot name="leading" />

      <div class="flex-1" />

      <span class="grid min-w-0 justify-items-end">
        <Transition v-bind="crossfade">
          <p v-if="inlineError" :key="inlineError" class="[grid-area:1/1] max-w-full text-xs text-danger truncate wow-shake" :title="inlineError">
            {{ inlineError }}
          </p>
          <ShortcutHint v-else class="[grid-area:1/1] max-md:hidden" keys="Ctrl+Enter">to submit</ShortcutHint>
        </Transition>
      </span>

      <Button
        size="sm"
        class="ml-auto"
        :disabled="!draft.trim() || submitting"
        @click="submit"
      >
        <BusyLabel :busy="submitting">Reply</BusyLabel>
      </Button>
    </div>
  </div>
</template>
