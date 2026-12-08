<script setup lang="ts">
/** A page listing things of one kind in a centred column under a heading. */
defineProps<{ title: string; description: string }>()
</script>

<template>
  <div data-vim-pane class="h-full overflow-y-auto">
    <div class="mx-auto flex max-w-3xl flex-col gap-4 p-6">
      <header>
        <h1 class="text-lg font-semibold">{{ title }}</h1>
        <p class="text-sm text-muted-foreground">{{ description }}</p>
      </header>
      <slot />
    </div>
  </div>
</template>
