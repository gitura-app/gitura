<script setup lang="ts">
/**
 * SplitRunButton — a split button for running commands against comment content.
 *
 * Left part: runs the default command (or the only command) immediately.
 * Right part (chevron): opens a dropdown listing all commands to pick from.
 *
 * The default is the one set for its kind, else the one for all kinds, else the first command.
 */
import { computed, ref } from 'vue'
import { Play, ChevronDown, Loader2 } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { errorMessage } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  DropdownMenuSeparator,
  DropdownMenuLabel,
} from '@/components/ui/dropdown-menu'
import type * as model from '@/types/model'
import { defaultCommandFor, type RunKind } from '@/composables/useCommands'
import { useReviewTarget } from '@/composables/useReviewTarget'
import { runCommands } from '@/composables/useRuns'

const props = defineProps<{
  /** All configured commands */
  commands: model.CommandDTO[]
  /** What the input is; picks the default command */
  kind: RunKind
  /** The text to pass as input to the command */
  input: string
  /** Label for the primary button */
  label?: string
  /** Button size variant */
  size?: 'sm' | 'default'
  /** Thread root ID to associate this run with (0 = unlinked) */
  threadRootId?: number
  /** Comment ID to associate this run with (0 = unlinked) */
  commentId?: number
  /** File and line of a pending comment, which has no thread to take them from */
  path?: string
  line?: number
  disabled?: boolean
}>()

const emit = defineEmits<{
  /** A run is being started; a click while one is starting is ignored and emits nothing. */
  (e: 'start'): void
  (e: 'ran', runs: model.RunResult[]): void
}>()

const target = useReviewTarget()

const running = ref(false)
/** Counts the runs started here; each one bursts a ring out of the button. */
const burst = ref(0)

/** The command that fires when clicking the primary button. */
const primaryCommand = computed((): model.CommandDTO | null => {
  if (props.commands.length === 0) return null
  const def = props.commands.find((c) => c.name === defaultCommandFor(props.kind))
  return def ?? props.commands[0]
})

async function runCommand(cmd: model.CommandDTO): Promise<void> {
  if (running.value) return
  running.value = true
  emit('start')
  burst.value++
  try {
    const runs = await runCommands(target(), [cmd.name], props.input, {
      thread_root_id: props.threadRootId ?? 0,
      comment_id: props.commentId ?? 0,
      path: props.path ?? '',
      line: props.line ?? 0,
    })
    // An unknown command name (deleted elsewhere) starts nothing.
    if (runs?.length) emit('ran', runs)
  } catch (err) {
    toast.error('Could not run the command: ' + errorMessage(err))
  } finally {
    running.value = false
  }
}

function handlePrimary(): void {
  if (primaryCommand.value) void runCommand(primaryCommand.value)
}

const btnSize = computed(() => props.size ?? 'sm')
</script>

<template>
  <!-- The two halves squish as one piece, so their own press squish is switched off. -->
  <div
    v-if="commands.length > 0"
    class="relative flex items-center transition-[scale] duration-slower ease-spring active:scale-x-110 active:scale-y-85 active:duration-faster"
  >
    <span v-if="burst" :key="burst" aria-hidden="true" class="pointer-events-none absolute inset-0 rounded-md wow-ring" />
    <!-- Primary action button -->
    <Button
      :size="btnSize"
      :aria-busy="running"
      :disabled="disabled"
      variant="ghost"
      class="rounded-r-none border-r-0 gap-1.5 bg-muted/60 hover:bg-muted active:scale-100"
      @click="handlePrimary"
    >
      <!-- runCommands answers as soon as the run starts: the spinner replaces the icon, and nothing is disabled, only when that wait is real -->
      <span class="grid *:col-start-1 *:row-start-1">
        <Play class="h-3 w-3 text-success transition-opacity" :class="running && 'opacity-0 delay-200'" />
        <Transition
          enter-active-class="transition-opacity delay-200"
          enter-from-class="opacity-0"
          leave-active-class="transition-opacity duration-fast"
          leave-to-class="opacity-0"
        >
          <span v-if="running">
            <Loader2 class="h-3 w-3 animate-spin text-success" />
          </span>
        </Transition>
      </span>
      <span v-if="label" class="text-xs">{{ label }}</span>
    </Button>

    <!-- Chevron dropdown trigger -->
    <DropdownMenu>
      <DropdownMenuTrigger as-child>
        <Button
          :size="btnSize"
          :disabled="disabled"
          variant="ghost"
          class="rounded-l-none px-1 bg-muted/60 hover:bg-muted active:scale-100"
          :aria-label="`Run with a different command`"
        >
          <ChevronDown class="h-3 w-3" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" class="min-w-[180px]">
        <DropdownMenuLabel class="text-xs font-medium text-muted-foreground">
          Run with…
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          v-for="cmd in commands"
          :key="cmd.name"
          class="flex flex-col items-start gap-0.5 cursor-pointer"
          @click="runCommand(cmd)"
        >
          <span class="text-sm font-medium">{{ cmd.name }}</span>
          <span class="text-xs text-muted-foreground font-mono truncate max-w-[200px]">{{ cmd.command }}</span>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </div>
</template>
