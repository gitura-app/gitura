<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { computed, ref } from 'vue'
import type * as model from '@/types/model'
import { CommitSuggestion } from '@/api/pr'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { CheckCircle2, GitCommit } from '@lucide/vue'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import SwapBox from '@/components/motion/SwapBox.vue'
import { collapse, collapsible } from '@/components/motion/motion'
import { SectionHeading } from '@/components/layout'
import { useReviewPR } from '@/composables/useReviewTarget'

const props = defineProps<{
  comment: model.ReviewCommentDTO
}>()

const emit = defineEmits<{
  (e: 'committed', result: model.SuggestionCommitResult): void
}>()

const pr = useReviewPR()

// Parse the suggestion block lines for display.
function parseSuggestionLines(body: string): string[] {
  const lines = body.split('\n')
  const result: string[] = []
  let inside = false
  for (const line of lines) {
    const stripped = line.replace(/\r$/, '')
    if (!inside && stripped.startsWith('```suggestion')) {
      inside = true
      continue
    }
    if (inside && stripped === '```') break
    if (inside) result.push(stripped)
  }
  return result
}

const suggestionLines = computed(() => parseSuggestionLines(props.comment.body))

// UI state
const showInput = ref(false)
// The comment as it read when the user chose to commit it: an edit arriving while they type is refused.
let chosenBody = ''
const commitMessage = ref('Apply suggestion from review')
const submitting = ref(false)
const error = ref('')
const committed = ref<model.SuggestionCommitResult | null>(null)

function openInput() {
  showInput.value = true
  chosenBody = props.comment.body
  error.value = ''
}

async function handleCommit() {
  if (!commitMessage.value.trim()) {
    error.value = 'Commit message is required.'
    return
  }
  submitting.value = true
  try {
    const result = await CommitSuggestion(pr, props.comment.id, chosenBody, commitMessage.value.trim())
    error.value = ''
    committed.value = result
    showInput.value = false
    emit('committed', result)
  } catch (e: unknown) {
    const msg = errorMessage(e)
    if (msg.includes('github:conflict')) {
      error.value = 'Conflict: the file has changed since this suggestion was made. Please re-review the latest version.'
    } else if (msg.startsWith('validation:')) {
      error.value = msg.replace('validation:', '').trim()
    } else if (msg.startsWith('conflict:')) {
      const shown = chosenBody !== props.comment.body
      error.value = shown ? 'This suggestion was edited. Check the new version above, then commit it.' : 'This suggestion was edited. Refresh to see the latest version.'
      chosenBody = props.comment.body
    } else {
      error.value = msg.replace('github:', '').trim() || 'Failed to commit suggestion.'
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div
    v-if="comment.is_suggestion"
    class="rounded-md border border-border bg-muted/30 overflow-hidden"
    aria-label="Suggestion block"
  >
    <!-- Suggestion diff preview -->
    <div class="px-3 pt-2 pb-1">
      <SectionHeading as="span">Suggested change</SectionHeading>
    </div>
    <pre
      class="font-mono text-xs overflow-x-auto px-3 pb-3 whitespace-pre"
      aria-label="Suggested code"
    ><template v-for="(line, i) in suggestionLines" :key="i"><span class="block bg-diff-add-bg/15 text-diff-add">+{{ line }}</span></template></pre>

    <SwapBox class="border-t border-border">
      <div
        v-if="committed"
        class="flex items-center gap-2 px-3 py-2 bg-muted/20 text-sm text-success"
      >
        <CheckCircle2 class="h-4 w-4 shrink-0" aria-hidden="true" />
        <span>Committed: </span>
        <a
          :href="committed.html_url"
          target="_blank"
          rel="noopener noreferrer"
          class="font-mono underline hover:no-underline"
          aria-label="View commit on GitHub"
        >{{ committed.commit_sha.slice(0, 7) }}</a>
      </div>

      <div v-else-if="!showInput" class="px-3 py-2">
        <Button
          size="sm"
          variant="outline"
          class="gap-2"
          aria-label="Accept suggestion and commit"
          @click="openInput"
        >
          <GitCommit class="h-4 w-4" aria-hidden="true" />
          Accept Suggestion
        </Button>
      </div>

      <div v-else class="px-3 py-2">
        <div class="flex gap-2">
          <Input
            v-model="commitMessage"
            placeholder="Commit message…"
            class="text-sm h-8 flex-1 "
            aria-label="Commit message"
            :disabled="submitting"
            @keydown.enter="handleCommit"
          />
          <Button
            size="sm"
           
            :disabled="submitting || !commitMessage.trim()"
            aria-label="Confirm and commit suggestion"
            @click="handleCommit"
          >
            <BusyLabel :busy="submitting">Commit</BusyLabel>
          </Button>
          <Button
            size="sm"
            variant="ghost"
           
            :disabled="submitting"
            aria-label="Cancel committing suggestion"
            @click="showInput = false; error = ''"
          >
            Cancel
          </Button>
        </div>
        <Transition v-bind="collapse">
          <div v-if="error" :class="collapsible">
            <div class="min-h-0"><p class="pt-2 text-xs text-destructive" role="alert">{{ error }}</p></div>
          </div>
        </Transition>
      </div>
    </SwapBox>
  </div>
</template>
