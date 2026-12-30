<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { PageState } from '@/components/layout'
import { unignorePR, useIgnoredPRs } from '@/composables/useIgnoredPRs'
import { Eye, EyeOff } from '@lucide/vue'
import SettingsToggles from './SettingsToggles.vue'
import { card, row, rowDelay, rows } from './styles'

defineProps<{ bursts: Record<string, number> }>()
const emit = defineEmits<{ burst: [key: string] }>()

const { ignoredPRs } = useIgnoredPRs()
</script>

<template>
  <SettingsToggles section="prList" :bursts="bursts" @burst="emit('burst', $event)" />
  <p class="pt-3 text-xs text-muted-foreground">
    The pull request list hides these repositories and pull requests. To add one, open the ignore menu on its row in the list.
  </p>
  <TransitionGroup tag="ul" v-bind="rows" :class="card" aria-label="Ignored pull requests list">
    <li v-if="ignoredPRs.length === 0" key="empty" class="grid">
      <div class="min-h-0 overflow-hidden">
        <PageState :icon="EyeOff">No ignored repositories or pull requests.</PageState>
      </div>
    </li>
    <li v-for="(entry, i) in ignoredPRs" :key="`item:${entry}`" class="grid">
      <div class="min-h-0 overflow-hidden">
        <div :class="[row, 'group wow-rise py-2']" :style="{ '--i': rowDelay(i) }">
          <span class="min-w-0 flex-1 font-mono text-sm break-all">{{ entry }}</span>
          <Button
            variant="ghost"
            size="icon-2xs"
            class="text-muted-foreground opacity-0 transition-opacity hover:text-foreground group-hover:opacity-100 max-md:opacity-100 focus-visible:opacity-100"
            :aria-label="`Show ${entry} in the list again`"
            title="Show in the list again"
            @click="unignorePR(entry)"
          >
            <Eye class="size-3.5" aria-hidden="true" />
          </Button>
        </div>
      </div>
    </li>
  </TransitionGroup>
</template>
