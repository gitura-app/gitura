<script lang="ts">
import { ref } from 'vue'
import { toast } from 'vue-sonner'
import { desktop } from '@/lib/platform/desktop'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'

export function useSettingsServer() {
  // null until loaded, so neither the address form nor the followed server is painted before it arrives.
  const serverLink = ref<model.ServerLink | null>(null)
  const serverURL = ref('')
  const serverError = ref('')
  const connecting = ref(false)
  const disconnecting = ref(false)
  const withoutPrefix = (e: unknown) => errorMessage(e).replace(/^(validation|server|keyring):\s*/, '')

  async function loadServerLink(): Promise<void> {
    try {
      serverLink.value = await (await desktop()).GetServerLink()
    } catch (e: unknown) {
      serverError.value = withoutPrefix(e)
    }
  }

  async function connectServer(url: string): Promise<void> {
    if (connecting.value) return
    if (!url.trim()) {
      serverError.value = 'Enter the server’s address.'
      return
    }
    connecting.value = true
    serverError.value = ''
    try {
      serverLink.value = await (await desktop()).ConnectServer(url.trim())
      serverURL.value = ''
      toast('Server connected.')
    } catch (e: unknown) {
      serverError.value = withoutPrefix(e)
    } finally {
      connecting.value = false
    }
  }

  async function disconnectServer(): Promise<void> {
    if (disconnecting.value) return
    disconnecting.value = true
    serverError.value = ''
    try {
      await (await desktop()).DisconnectServer()
    } catch (e: unknown) {
      serverError.value = withoutPrefix(e)
    }
    await loadServerLink()
    disconnecting.value = false
  }

  return { serverLink, serverURL, serverError, connecting, disconnecting, loadServerLink, connectServer, disconnectServer }
}

export type SettingsServerState = ReturnType<typeof useSettingsServer>
</script>

<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import BusyLabel from '@/components/motion/BusyLabel.vue'
import { alarm, box, card, fade, row } from './styles'

const props = defineProps<{ state: SettingsServerState }>()
const { serverLink, serverURL, serverError, connecting, disconnecting, connectServer, disconnectServer } = props.state
// vue-tsc mistypes the rest of the template when a static attribute holds "https://".
const serverExample = 'e.g. https://gitura.example.com'
</script>

<template>
  <p class="text-xs text-muted-foreground">
    Follow a gitura server to answer your inbox, guided reviews and design grills on any computer you use.
    While gitura follows one, it shows the server’s instead of this computer’s, and
    <code class="font-mono">gitura mcp</code> and <code class="font-mono">gitura inbox</code> on this
    computer relay to it, signed in with the app.
  </p>
  <div v-if="serverLink?.url" :class="card">
    <div :class="[row, 'wow-rise']">
      <div class="min-w-0 flex-1">
        <p class="truncate font-mono text-sm">{{ serverLink.url }}</p>
        <p class="text-xs text-muted-foreground">
          {{ serverLink.signed_in ? 'Signed in.' : 'Signed out. Sign in again to see the server’s inbox, reviews and grills.' }}
        </p>
      </div>
      <Button v-if="!serverLink.signed_in" size="sm" :disabled="connecting || disconnecting" @click="connectServer(serverLink.url)">
        <BusyLabel :busy="connecting">Sign in again</BusyLabel>
      </Button>
      <Button variant="ghost" size="sm" :disabled="connecting || disconnecting" @click="disconnectServer">
        <BusyLabel :busy="disconnecting">Disconnect</BusyLabel>
      </Button>
    </div>
  </div>
  <form v-else-if="serverLink" :class="[box, row, 'wow-rise']" @submit.prevent="connectServer(serverURL)">
    <Input
      v-model="serverURL"
      type="url"
      aria-label="Server address"
      :placeholder="serverExample"
      class="flex-1"
      :disabled="connecting"
    />
    <Button type="submit" size="sm" :disabled="connecting"><BusyLabel :busy="connecting">Connect</BusyLabel></Button>
  </form>
  <Transition v-bind="fade">
    <p v-if="connecting" class="text-xs text-muted-foreground" role="status">
      Sign in on the page your browser opened. gitura waits up to 5 minutes.
    </p>
  </Transition>
  <Transition v-bind="alarm">
    <p v-if="serverError" class="text-xs text-destructive" role="alert">{{ serverError }}</p>
  </Transition>
</template>
