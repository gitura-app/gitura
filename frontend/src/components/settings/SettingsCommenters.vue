<script lang="ts">
import { ref } from 'vue'
import { GetIgnoredCommenters, AddIgnoredCommenter, RemoveIgnoredCommenter } from '@/api/preferences'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'

export function useSettingsCommenters() {
  // null until loaded, so the empty state is never painted before the list arrives.
  const commenters = ref<model.IgnoredCommenterDTO[] | null>(null)
  const loadError = ref('')

  const composingCommenter = ref(false)
  const newLogin = ref('')
  const commenterError = ref('')
  const adding = ref(false)

  async function load(): Promise<void> {
    try {
      commenters.value = await GetIgnoredCommenters()
    } catch (e: unknown) {
      loadError.value = errorMessage(e)
    }
  }

  function closeCommenterInput(): void {
    composingCommenter.value = false
    newLogin.value = ''
    commenterError.value = ''
  }

  async function handleAdd() {
    const login = newLogin.value.trim()
    if (adding.value) return
    if (!login) {
      commenterError.value = 'Enter a GitHub username.'
      return
    }
    adding.value = true
    try {
      await AddIgnoredCommenter(login)
      commenters.value = await GetIgnoredCommenters()
      closeCommenterInput()
    } catch (e: unknown) {
      commenterError.value = errorMessage(e)
    } finally {
      adding.value = false
    }
  }

  async function handleRemove(login: string) {
    try {
      await RemoveIgnoredCommenter(login)
      commenters.value = (commenters.value ?? []).filter((c) => c.login !== login)
      commenterError.value = ''
    } catch (e: unknown) {
      commenterError.value = 'Could not remove the commenter: ' + errorMessage(e)
    }
  }

  return { commenters, loadError, composingCommenter, newLogin, commenterError, adding, load, closeCommenterInput, handleAdd, handleRemove }
}

export type SettingsCommentersState = ReturnType<typeof useSettingsCommenters>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import { Input } from '@/components/ui/input'
import { Trash2, UserX } from '@lucide/vue'
import { alarm, box, row, rowDelay, rows } from './styles'

const props = defineProps<{ state: SettingsCommentersState }>()
const { commenters, loadError, composingCommenter, newLogin, commenterError, adding, closeCommenterInput, handleAdd, handleRemove } = props.state
const vFocus = { mounted: (el: HTMLElement) => el.focus() }
</script>

<template>
  <p class="text-xs text-muted-foreground">
    Comments from these GitHub usernames are hidden in the review view.
  </p>
  <div :class="box">
    <Transition v-bind="rows">
      <div v-if="composingCommenter" class="grid">
        <div class="min-h-0 overflow-hidden">
          <div :class="[row, 'border-b border-border']">
            <Input
              v-focus
              v-model="newLogin"
              placeholder="GitHub username"
              class="h-8 flex-1 text-sm"
              aria-label="GitHub username to ignore"
              @keydown.enter="handleAdd"
            />
            <Button variant="ghost" size="sm" :disabled="adding" @click="closeCommenterInput">Cancel</Button>
            <Button size="sm" :disabled="!newLogin.trim()" aria-label="Add ignored commenter" @click="handleAdd">
              Add
            </Button>
          </div>
        </div>
      </div>
    </Transition>
    <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Ignored commenters list">
      <li v-if="loadError" key="error" class="grid" role="alert">
        <div class="min-h-0 overflow-hidden">
          <p class="px-4 py-3 text-xs text-danger">{{ loadError }}</p>
        </div>
      </li>
      <li v-else-if="commenters?.length === 0" key="empty" class="grid">
        <div class="min-h-0 overflow-hidden">
          <PageState :icon="UserX">No ignored commenters.</PageState>
        </div>
      </li>
      <li v-for="(item, i) in loadError ? [] : commenters ?? []" :key="`item:${item.login}`" class="grid">
        <div class="min-h-0 overflow-hidden">
          <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
            <span class="flex-1 font-mono text-sm">{{ item.login }}</span>
            <Button
              variant="ghost"
              size="icon-2xs"
              class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
              :aria-label="`Remove ${item.login} from ignored commenters`"
              title="Remove"
              @click="handleRemove(item.login)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </Button>
          </div>
        </div>
      </li>
    </TransitionGroup>
  </div>
  <Transition v-bind="alarm">
    <p v-if="commenterError" class="text-xs text-danger" role="alert">{{ commenterError }}</p>
  </Transition>
</template>
