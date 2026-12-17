<script setup lang="ts">
import { Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { useAppearance, setAppearance, appearanceOptions, systemFontOptions, type AppearanceKey } from '@/composables/useAppearance'
import { card, row } from './styles'

const { appearance } = useAppearance()
const appearanceRows: { key: AppearanceKey; label: string; hint: string }[] = [
  { key: 'text_font', label: 'Text font', hint: 'Used for prose, comments and the interface.' },
  { key: 'code_font', label: 'Code font', hint: 'Used for diffs and code blocks.' },
  { key: 'text_size', label: 'Text size', hint: 'Base size for text across the app.' },
  { key: 'theme', label: 'Theme', hint: 'Also in the account menu.' },
]
</script>

<template>
  <div :class="card">
    <div v-for="(r, i) in appearanceRows" :key="r.key" :class="[row, 'wow-rise']" :style="{ '--i': i }">
      <div class="min-w-0 flex-1">
        <p :id="`appearance-${r.key}-label`" class="text-sm font-medium">{{ r.label }}</p>
        <p class="text-xs text-muted-foreground">{{ r.hint }}</p>
      </div>
      <Select :model-value="appearance[r.key]" @update:model-value="setAppearance(r.key, String($event))">
        <SelectTrigger :aria-labelledby="`appearance-${r.key}-label`" class="h-8 w-44">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="option in appearanceOptions[r.key]" :key="option.value" :value="option.value">
            {{ option.label }}
          </SelectItem>
          <SelectGroup v-if="systemFontOptions(r.key).length">
            <SelectLabel class="px-2 py-1.5 text-xs text-muted-foreground">Installed</SelectLabel>
            <SelectItem v-for="option in systemFontOptions(r.key)" :key="option.value" :value="option.value">
              {{ option.label }}
            </SelectItem>
          </SelectGroup>
        </SelectContent>
      </Select>
    </div>
    <div :class="[row, 'wow-rise']" :style="{ '--i': appearanceRows.length }">
      <div class="min-w-0 flex-1">
        <p id="appearance-effects-label" class="text-sm font-medium">Effects</p>
        <p class="text-xs text-muted-foreground">Springs, glows and confetti. Off keeps only quiet fades.</p>
      </div>
      <Switch
        :model-value="appearance.effects !== 'off'"
        aria-labelledby="appearance-effects-label"
        @update:model-value="setAppearance('effects', $event ? 'on' : 'off')"
      />
    </div>
  </div>
</template>
