<script setup lang="ts">
import { ChevronRight, Terminal } from '@lucide/vue'
import type * as model from '@/types/model'
import { shellQuote } from '@/lib/agents/inbox'

/** What responding to an item runs, so it is never hidden: the program in a line, the whole command on opening. */
defineProps<{ item: model.InboxItem }>()
</script>

<template>
  <div class="space-y-1 text-xs">
    <details v-if="item.reply_command" class="group">
      <summary class="flex cursor-pointer list-none items-center gap-1.5 text-muted-foreground transition-colors duration-fast hover:text-foreground">
        <Terminal class="size-3.5 shrink-0" aria-hidden="true" />
        <span>Runs <code class="font-mono">{{ item.reply_command.argv[0] }}</code> when you respond</span>
        <ChevronRight class="size-3.5 shrink-0 transition-transform duration-fast group-open:rotate-90" aria-hidden="true" />
      </summary>
      <div class="mt-2 space-y-1 rounded-md bg-muted p-2 animate-in fade-in-0 slide-in-from-top-1 animation-duration-fast">
        <code class="block font-mono break-all">{{ shellQuote(item.reply_command.argv) }}</code>
        <div v-if="item.reply_command.cwd" class="font-mono text-muted-foreground break-all">in {{ item.reply_command.cwd }}</div>
        <p class="text-muted-foreground">Your response goes to its standard input. No shell runs it.</p>
      </div>
    </details>
    <details v-else-if="item.reply_host" class="group">
      <summary class="flex cursor-pointer list-none items-center gap-1.5 text-muted-foreground transition-colors duration-fast hover:text-foreground">
        <Terminal class="size-3.5 shrink-0" aria-hidden="true" />
        <span>Runs a command on the agent’s machine when you respond</span>
        <ChevronRight class="size-3.5 shrink-0 transition-transform duration-fast group-open:rotate-90" aria-hidden="true" />
      </summary>
      <div class="mt-2 space-y-1 rounded-md bg-muted p-2 animate-in fade-in-0 slide-in-from-top-1 animation-duration-fast">
        <div class="font-mono break-all">{{ item.reply_host }}</div>
        <p class="text-muted-foreground">That machine keeps the command, so gitura never sees it. Your response goes to its standard input, and the result shows in the conversation above.</p>
      </div>
    </details>
    <p v-else class="flex items-center gap-1.5 text-muted-foreground">
      <Terminal class="size-3.5 shrink-0" aria-hidden="true" />
      No reply command: the agent reads your response from gitura.
    </p>
    <p v-if="item.done_on_response" class="pl-5 text-muted-foreground">Moves to done once the agent gets your response.</p>
  </div>
</template>
