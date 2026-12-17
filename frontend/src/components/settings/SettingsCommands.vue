<script lang="ts">
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'
import { desktop } from '@/lib/platform/desktop'
import { errorMessage } from '@/lib/utils'
import type * as model from '@/types/model'
import { RUN_KINDS, commands, defaultCommands, loadDefaultCommands, type RunKind } from '@/composables/useCommands'

export function useSettingsCommands(burst: (key: string) => void) {
  const loadCmdError = ref('')

  const composingCmd = ref(false)
  const editingCmd = ref<model.CommandDTO | null>(null)
  const addCmdError = ref('')
  // Bumped whenever the composer opens or closes, so a slow save only closes the session that started it.
  let composerSession = 0

  function openComposer(cmd: model.CommandDTO | null): void {
    composerSession++
    editingCmd.value = cmd
    composingCmd.value = true
    addCmdError.value = ''
  }

  function closeComposer(): void {
    composerSession++
    composingCmd.value = false
    editingCmd.value = null
    addCmdError.value = ''
  }

  const overrideCount = computed(() => RUN_KINDS.filter((k) => defaultCommands.value[k.id]).length)
  const perKindOpen = ref(false)

  async function load(): Promise<void> {
    try {
      commands.value = await (await desktop()).GetCommands()
    } catch (e: unknown) {
      loadCmdError.value = errorMessage(e)
    }
    await loadDefaultCommands()
    perKindOpen.value = overrideCount.value > 0
  }

  async function handleSetDefault(kind: 'all' | RunKind, name: string): Promise<void> {
    try {
      await (await desktop()).SetDefaultCommand(kind, name)
      const next = { ...defaultCommands.value, [kind]: name }
      if (!name) delete next[kind]
      defaultCommands.value = next
      burst(`default:${kind}`)
    } catch (e: unknown) {
      toast.error('Could not save the default command: ' + errorMessage(e))
    }
  }

  async function saveCommand(cmd: model.CommandDTO): Promise<void> {
    const editing = editingCmd.value
    const session = composerSession
    try {
      commands.value = editing ? await (await desktop()).UpdateCommand(editing.name, cmd) : await (await desktop()).AddCommand(cmd)
      if (editing) void loadDefaultCommands()
      if (session === composerSession) closeComposer()
    } catch (e: unknown) {
      if (session !== composerSession) return
      const msg = errorMessage(e)
      addCmdError.value = msg.replace(/^(validation|not_found):/, '').trim() || 'Failed to save command.'
    }
  }

  async function handleRemoveCommand(name: string) {
    try {
      commands.value = await (await desktop()).RemoveCommand(name)
      if (editingCmd.value?.name === name) closeComposer()
      void loadDefaultCommands()
    } catch {
      // ignore
    }
  }

  return {
    loadCmdError,
    composingCmd,
    editingCmd,
    addCmdError,
    overrideCount,
    perKindOpen,
    load,
    openComposer,
    closeComposer,
    handleSetDefault,
    saveCommand,
    handleRemoveCommand,
  }
}

export type SettingsCommandsState = ReturnType<typeof useSettingsCommands>
</script>

<script setup lang="ts">
import { cn } from '@/lib/utils'
import { rowTone } from '@/lib/listRow'
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import Reveal from '@/components/motion/Reveal.vue'
import CommandComposer from '@/components/run/CommandComposer.vue'
import { Trash2, Terminal, Pencil, ChevronDown } from '@lucide/vue'
import { createReusableTemplate } from '@vueuse/core'
import SettingsToggles from './SettingsToggles.vue'
import { alarm, box, card, ring, row, rowDelay, rows } from './styles'

const props = defineProps<{ state: SettingsCommandsState; bursts: Record<string, number> }>()
const emit = defineEmits<{ burst: [key: string] }>()
const {
  loadCmdError,
  composingCmd,
  editingCmd,
  addCmdError,
  overrideCount,
  perKindOpen,
  openComposer,
  closeComposer,
  handleSetDefault,
  saveCommand,
  handleRemoveCommand,
} = props.state

// Command names are trimmed, so no command can be called this.
const INHERIT = ' '
const allDefaultName = computed(() => defaultCommands.value.all || commands.value?.[0]?.name || '')
const [DefineDefaultRow, ReuseDefaultRow] = createReusableTemplate<{ kind: 'all' | RunKind; label: string; hint: string }>()
</script>

<template>
  <p class="text-xs text-muted-foreground">
    CLI commands to run on a comment.
    <code v-pre class="rounded bg-muted px-1 font-mono">{{instructions}}</code>
    is its text; leave it out to pipe the text to stdin.
  </p>
  <div :class="box">
    <Transition v-bind="rows">
      <div v-if="composingCmd" class="grid">
        <div class="min-h-0 overflow-hidden">
          <CommandComposer
            :key="editingCmd?.name ?? ':new'"
            class="border-b border-border"
            :editing="editingCmd"
            :save="saveCommand"
            @cancel="closeComposer"
          />
        </div>
      </div>
    </Transition>
    <TransitionGroup tag="ul" v-bind="rows" class="divide-y divide-border" aria-label="Commands list">
      <li v-if="loadCmdError" key="error" class="grid" role="alert">
        <div class="min-h-0 overflow-hidden">
          <p class="px-4 py-3 text-xs text-destructive">{{ loadCmdError }}</p>
        </div>
      </li>
      <li v-else-if="commands?.length === 0" key="empty" class="grid">
        <div class="min-h-0 overflow-hidden">
          <PageState :icon="Terminal">No commands configured.</PageState>
        </div>
      </li>
      <li v-for="(cmd, i) in loadCmdError ? [] : commands ?? []" :key="`item:${cmd.name}`" class="grid">
        <div class="min-h-0 overflow-hidden">
          <div :class="[row, 'group wow-rise py-2.5 transition-colors', editingCmd?.name === cmd.name && rowTone(true)]" :style="{ '--i': rowDelay(i) }">
            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium">{{ cmd.name }}</p>
              <p class="truncate font-mono text-xs text-muted-foreground">{{ cmd.command }}</p>
            </div>
            <Button
              variant="ghost"
              size="icon-2xs"
              class="shrink-0 text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
              :aria-label="`Edit command ${cmd.name}`"
              title="Edit"
              @click="openComposer(cmd)"
            >
              <Pencil class="size-3.5" aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="icon-2xs"
              class="shrink-0 text-destructive opacity-0 transition-opacity hover:text-destructive group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
              :aria-label="`Remove command ${cmd.name}`"
              @click="handleRemoveCommand(cmd.name)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </Button>
          </div>
        </div>
      </li>
    </TransitionGroup>
  </div>
  <Transition v-bind="alarm">
    <p v-if="addCmdError" class="text-xs text-destructive" role="alert">{{ addCmdError }}</p>
  </Transition>
  <DefineDefaultRow v-slot="{ kind, label, hint }">
    <div :class="cn(row, kind !== 'all' && 'py-2')">
      <p class="min-w-0 flex-1 text-sm" :class="kind === 'all' ? 'flex flex-col' : 'truncate'">
        <span :id="`default-${kind}-label`" class="font-medium">{{ label }}</span>
        <span v-if="hint" :id="`default-${kind}-hint`" class="text-xs text-muted-foreground" :class="kind !== 'all' && 'ml-2'">{{ hint }}</span>
      </p>
      <span class="relative inline-flex shrink-0 rounded-md">
        <Select
          :model-value="defaultCommands[kind] || (kind === 'all' ? allDefaultName : INHERIT)"
          @update:model-value="handleSetDefault(kind, $event === INHERIT ? '' : String($event))"
        >
          <SelectTrigger
            :aria-labelledby="`default-${kind}-label default-${kind}-value`"
            :aria-describedby="hint ? `default-${kind}-hint` : undefined"
            class="h-8 w-52"
          >
            <!-- Custom content: the item text would show "Same as all targets" instead of the command it resolves to. -->
            <SelectValue :id="`default-${kind}-value`" :class="!defaultCommands[kind] && kind !== 'all' && 'text-muted-foreground'">
              {{ defaultCommands[kind] || allDefaultName }}
              <span v-if="!defaultCommands[kind] && kind !== 'all'" class="sr-only">(same as all targets)</span>
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem v-if="kind !== 'all'" :value="INHERIT">Same as all targets</SelectItem>
            <SelectItem v-for="c in commands" :key="c.name" :value="c.name">{{ c.name }}</SelectItem>
          </SelectContent>
        </Select>
        <span v-if="bursts[`default:${kind}`]" :key="bursts[`default:${kind}`]" :class="ring" aria-hidden="true" />
      </span>
    </div>
  </DefineDefaultRow>
  <div v-if="commands?.length" :class="[card, 'wow-rise']">
    <ReuseDefaultRow kind="all" label="Default command" hint="Fires unless a target below has its own" />
    <div>
      <button
        type="button"
        :class="cn(row, 'w-full py-2 text-left text-sm transition-colors', rowTone(), !perKindOpen && 'rounded-b-lg')"
        :aria-expanded="perKindOpen"
        aria-controls="per-target-defaults"
        @click="perKindOpen = !perKindOpen"
      >
        <span class="flex min-w-0 flex-1 flex-col">
          <span class="font-medium">Customize per target</span>
          <span class="text-xs text-muted-foreground">Pick a different command for some run buttons</span>
        </span>
        <span v-if="overrideCount" class="text-xs text-muted-foreground">{{ overrideCount }} set</span>
        <ChevronDown class="size-4 shrink-0 text-muted-foreground transition-transform duration-fast" :class="perKindOpen && 'rotate-180'" aria-hidden="true" />
      </button>
      <Reveal id="per-target-defaults" :open="perKindOpen" axis="y">
        <div class="divide-y divide-border border-t border-border">
          <ReuseDefaultRow v-for="k in RUN_KINDS" :key="k.id" :kind="k.id" :label="k.label" :hint="k.hint" />
        </div>
      </Reveal>
    </div>
  </div>
  <SettingsToggles section="commands" :bursts="bursts" @burst="emit('burst', $event)" />
</template>
