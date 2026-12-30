<script lang="ts">
import { ref } from 'vue'
import { ListMCPSignIns, RevokeMCPSignIn } from '@/api/mcp'
import { errorMessage } from '@/lib/utils'
import type { MCPSignIn } from '@/types/model'

export function useSettingsAgents() {
  // null until loaded, so the empty state is never painted before the list arrives.
  const signIns = ref<MCPSignIn[] | null>(null)
  const signInError = ref('')

  async function loadSignIns(): Promise<void> {
    try {
      signIns.value = await ListMCPSignIns()
      signInError.value = ''
    } catch (e: unknown) {
      signInError.value = errorMessage(e)
    }
  }

  async function handleRevokeSignIn(id: number): Promise<void> {
    let failure = ''
    try {
      await RevokeMCPSignIn(id)
    } catch (e: unknown) {
      failure = 'Could not sign out the agent: ' + errorMessage(e)
    }
    await loadSignIns()
    if (failure) signInError.value = failure
  }

  return { signIns, signInError, loadSignIns, handleRevokeSignIn }
}

export type SettingsAgentsState = ReturnType<typeof useSettingsAgents>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import { Bot, Trash2 } from '@lucide/vue'
import { formatDateTime } from '@/lib/time'
import { alarm, box, row, rowDelay, rows } from './styles'

const props = defineProps<{ state: SettingsAgentsState }>()
const { signIns, signInError, handleRevokeSignIn } = props.state
const origin = window.location.origin
</script>

<template>
  <p class="text-xs text-muted-foreground">
    Agents you allowed to use gitura through MCP sign-in. Connect one to
    <code class="font-mono max-md:break-all">{{ origin }}/mcp</code>, or run
    <code class="font-mono max-md:break-all">gitura mcp --server {{ origin }}</code>
    on your computer. Signing an agent out stops its access at once.
  </p>
  <div :class="box">
    <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Signed-in agents">
      <li v-if="signIns?.length === 0" key="empty" class="grid">
        <div class="min-h-0 overflow-hidden">
          <PageState :icon="Bot">No agents signed in.</PageState>
        </div>
      </li>
      <li v-for="(s, i) in signIns ?? []" :key="`signin:${s.id}`" class="grid">
        <div class="min-h-0 overflow-hidden">
          <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
            <div class="min-w-0 flex-1">
              <p class="truncate text-sm font-medium">{{ s.client_name }}</p>
              <p class="text-xs text-muted-foreground">
                Signed in {{ formatDateTime(s.created_at) }} ·
                {{ s.last_used_at ? `last used ${formatDateTime(s.last_used_at)}` : 'not used yet' }}
              </p>
            </div>
            <Button
              variant="ghost"
              size="icon-2xs"
              class="text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
              :aria-label="`Sign out ${s.client_name}`"
              title="Sign out"
              @click="handleRevokeSignIn(s.id)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </Button>
          </div>
        </div>
      </li>
    </TransitionGroup>
  </div>
  <Transition v-bind="alarm">
    <p v-if="signInError" class="text-xs text-danger" role="alert">{{ signInError }}</p>
  </Transition>
</template>
