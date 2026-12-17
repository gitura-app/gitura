<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Separator } from '@/components/ui/separator'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import CountUp from '@/components/motion/CountUp.vue'
import { SectionHeading, SidePane } from '@/components/layout'
import type { usePRFilters } from '@/composables/usePRFilters'
import type * as model from '@/types/model'

const props = defineProps<{
  filters: ReturnType<typeof usePRFilters>
  /** The loaded PRs before the filters, which the suggestions and counts come from. */
  items: model.PRListItem[]
  /** On a phone the filters show only while open. */
  open: boolean
  arriving: boolean
}>()

const emit = defineEmits<{
  /** The user typed into a text filter: the list changes without motion. */
  (e: 'typed'): void
}>()

/** Distinct sorted repo names of the loaded PRs, before the filters. */
const repoOptions = computed<string[]>(() => {
  const seen = new Set<string>()
  props.items.forEach((pr) => seen.add(`${pr.owner}/${pr.repo}`))
  return Array.from(seen).sort()
})

/** How many loaded PRs each involvement brings. */
const involved = computed(() => {
  const items = props.items
  return {
    author: items.filter((pr) => pr.is_author).length,
    assignee: items.filter((pr) => pr.is_assignee).length,
    reviewer: items.filter((pr) => pr.is_reviewer).length,
  }
})

// ── Repo combobox state ───────────────────────────────────────────────────────

const repoSearch = ref('')
const repoDropdownOpen = ref(false)

const filteredRepoOptions = computed(() => {
  const q = repoSearch.value.toLowerCase()
  if (!q) return repoOptions.value
  return repoOptions.value.filter((r) => r.toLowerCase().includes(q))
})

function selectRepo(fullName: string): void {
  props.filters.pickRepo(fullName)
  repoSearch.value = fullName
  repoDropdownOpen.value = false
}

function onRepoBlur(): void {
  repoDropdownOpen.value = false
  const known = findOption(repoOptions.value, repoSearch.value)
  if (known) selectRepo(known)
  else if (repoSearch.value !== props.filters.repo.value) props.filters.repo.value = repoSearch.value.trim()
}

/** Typed text naming a loaded option counts as picking it, so exact matching is keyboard-reachable. */
function findOption(options: string[], typed: string): string | undefined {
  const q = typed.trim().toLowerCase()
  return q ? options.find((o) => o.toLowerCase() === q) : undefined
}

// Keep repoSearch in sync when filters.repo is cleared externally.
watch(props.filters.repo, (val) => {
  if (val === '') repoSearch.value = ''
})

/** Distinct sorted org names (owner portion) of the loaded PRs, before the filters. */
const orgOptions = computed<string[]>(() => {
  const seen = new Set<string>()
  props.items.forEach((pr) => seen.add(pr.owner))
  return Array.from(seen).sort()
})

// ── Org combobox state ────────────────────────────────────────────────────────

const orgSearch = ref('')
const orgDropdownOpen = ref(false)

const filteredOrgOptions = computed(() => {
  const q = orgSearch.value.toLowerCase()
  if (!q) return orgOptions.value
  return orgOptions.value.filter((o) => o.toLowerCase().includes(q))
})

function selectOrg(name: string): void {
  props.filters.pickOrg(name)
  orgSearch.value = name
  orgDropdownOpen.value = false
}

function onOrgBlur(): void {
  orgDropdownOpen.value = false
  const known = findOption(orgOptions.value, orgSearch.value)
  if (known) selectOrg(known)
  else if (orgSearch.value !== props.filters.org.value) props.filters.org.value = orgSearch.value.trim()
}

// Keep orgSearch in sync when filters.org is cleared externally.
watch(props.filters.org, (val) => {
  if (val === '') orgSearch.value = ''
})
</script>

<template>
  <SidePane aria-label="PR filters" :mobile-hidden="!open">
    <template #header>
      <span class="font-medium">Filters</span>
      <Button
        variant="ghost"
        size="xs"
        class="ml-auto text-muted-foreground transition-[opacity,visibility]"
        :class="filters.hasActiveFilters.value ? 'duration-base' : 'invisible opacity-0 duration-fast'"
        @click="filters.clearAllFilters()"
      >
        Clear all
      </Button>
    </template>
    <div class="min-h-0 flex-1 space-y-6 overflow-y-auto overflow-x-hidden p-4" :class="arriving && '*:wow-rise'">
      <!-- Involvement types -->
      <section class="[--i:1]">
        <SectionHeading class="mb-3">
          Involvement
        </SectionHeading>
        <div class="space-y-2">
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <Checkbox
              :model-value="filters.includeAuthor.value"
              :disabled="filters.isOnlyActiveInvolvement('author')"
              aria-label="Include PRs I authored"
              @update:model-value="filters.toggleAuthor()"
            />
            <span class="text-sm">Author</span>
            <CountUp :value="involved.author" class="ml-auto text-xs text-muted-foreground" />
          </label>
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <Checkbox
              :model-value="filters.includeAssignee.value"
              :disabled="filters.isOnlyActiveInvolvement('assignee')"
              aria-label="Include PRs assigned to me"
              @update:model-value="filters.toggleAssignee()"
            />
            <span class="text-sm">Assignee</span>
            <CountUp :value="involved.assignee" class="ml-auto text-xs text-muted-foreground" />
          </label>
          <label class="flex items-center gap-2 cursor-pointer select-none">
            <Checkbox
              :model-value="filters.includeReviewer.value"
              :disabled="filters.isOnlyActiveInvolvement('reviewer')"
              aria-label="Include PRs where I am a requested reviewer"
              @update:model-value="filters.toggleReviewer()"
            />
            <span class="text-sm">Reviewer</span>
            <CountUp :value="involved.reviewer" class="ml-auto text-xs text-muted-foreground" />
          </label>
        </div>
      </section>

      <Separator class="[--i:2]" />

      <!-- Repository filter (searchable from loaded results) -->
      <section class="[--i:3]">
        <SectionHeading class="mb-3">
          Repository
          <button
            class="ml-1 text-xs text-muted-foreground hover:text-foreground transition-[color,opacity,visibility]"
            :class="filters.repo.value ? 'duration-fast' : 'invisible opacity-0 duration-faster'"
            aria-label="Clear repository filter"
            @click="filters.clearRepo()"
          >
            ✕
          </button>
        </SectionHeading>
        <div class="relative">
          <Input
            v-model="repoSearch"
            placeholder="Search repos…"
            aria-label="Filter by repository"
            class="h-8 text-sm"
            @focus="repoDropdownOpen = true"
            @blur="onRepoBlur"
          />
          <Transition
            enter-active-class="animate-in fade-in-0 zoom-in-95 animation-duration-fast ease-out"
            leave-active-class="animate-out fade-out-0 zoom-out-95 animation-duration-faster ease-out"
          >
            <ul
              v-if="repoDropdownOpen && filteredRepoOptions.length > 0"
              class="absolute z-10 mt-1 w-full origin-top rounded-md border border-border bg-popover shadow-md max-h-48 overflow-auto text-sm"
              role="listbox"
              aria-label="Repository options"
            >
              <li
                v-for="opt in filteredRepoOptions"
                :key="opt"
                class="cursor-pointer px-3 py-1.5 hover:bg-accent"
                role="option"
                :aria-selected="filters.repo.value === opt"
                @mousedown.prevent="selectRepo(opt)"
              >
                {{ opt }}
              </li>
            </ul>
          </Transition>
        </div>
      </section>

      <!-- Organisation filter (searchable from loaded results) -->
      <section class="[--i:4]">
        <SectionHeading class="mb-3">
          Organisation
          <button
            class="ml-1 text-xs text-muted-foreground hover:text-foreground transition-[color,opacity,visibility]"
            :class="filters.org.value ? 'duration-fast' : 'invisible opacity-0 duration-faster'"
            aria-label="Clear organisation filter"
            @click="filters.clearOrg()"
          >
            ✕
          </button>
        </SectionHeading>
        <div class="relative">
          <Input
            v-model="orgSearch"
            placeholder="Search orgs…"
            aria-label="Filter by organisation"
            class="h-8 text-sm"
            @focus="orgDropdownOpen = true"
            @blur="onOrgBlur"
          />
          <Transition
            enter-active-class="animate-in fade-in-0 zoom-in-95 animation-duration-fast ease-out"
            leave-active-class="animate-out fade-out-0 zoom-out-95 animation-duration-faster ease-out"
          >
            <ul
              v-if="orgDropdownOpen && filteredOrgOptions.length > 0"
              class="absolute z-10 mt-1 w-full origin-top rounded-md border border-border bg-popover shadow-md max-h-48 overflow-auto text-sm"
              role="listbox"
              aria-label="Organisation options"
            >
              <li
                v-for="opt in filteredOrgOptions"
                :key="opt"
                class="cursor-pointer px-3 py-1.5 hover:bg-accent"
                role="option"
                :aria-selected="filters.org.value === opt"
                @mousedown.prevent="selectOrg(opt)"
              >
                {{ opt }}
              </li>
            </ul>
          </Transition>
        </div>
      </section>

      <!-- Author filter -->
      <section class="[--i:5]">
        <SectionHeading class="mb-3">
          PR Author
          <button
            class="ml-1 text-xs text-muted-foreground hover:text-foreground transition-[color,opacity,visibility]"
            :class="filters.author.value ? 'duration-fast' : 'invisible opacity-0 duration-faster'"
            aria-label="Clear author filter"
            @click="filters.clearAuthor()"
          >
            ✕
          </button>
        </SectionHeading>
        <Input
          v-model="filters.author.value"
          placeholder="github-login"
          aria-label="Filter by PR author"
          class="h-8 text-sm"
          @input="emit('typed')"
        />
      </section>

      <!-- Updated after filter -->
      <section class="[--i:6]">
        <SectionHeading class="mb-3">
          Updated after
          <button
            class="ml-1 text-xs text-muted-foreground hover:text-foreground transition-[color,opacity,visibility]"
            :class="filters.updatedAfter.value ? 'duration-fast' : 'invisible opacity-0 duration-faster'"
            aria-label="Clear date filter"
            @click="filters.clearUpdatedAfter()"
          >
            ✕
          </button>
        </SectionHeading>
        <Input
          v-model="filters.updatedAfter.value"
          type="date"
          aria-label="Filter by updated date"
          class="h-8 text-sm"
          @input="emit('typed')"
        />
      </section>

      <Separator class="[--i:7]" />

      <!-- Include drafts toggle -->
      <section class="flex items-center justify-between [--i:8]">
        <span class="text-sm">Include drafts</span>
        <Switch
          :model-value="filters.includeDrafts.value"
          aria-label="Include draft pull requests"
          @update:model-value="filters.toggleDrafts()"
        />
      </section>
    </div>
  </SidePane>
</template>
