<script setup lang="ts">
// The phone's stand-in for the side rail: the sections, or while a pull request is open, its review views.
import { computed } from 'vue'
import { FileDiff, FileUp, GitPullRequest, Inbox, LayoutList, MessageCircleQuestion, MessagesSquare, Route, Search } from '@lucide/vue'
import { DropdownMenuItem, DropdownMenuSeparator } from '@/components/ui/dropdown-menu'
import UserMenu from './UserMenu.vue'
import { paneBack } from '@/composables/useMobile'
import { useReviewTabs, type ReviewTab } from '@/composables/useReviewTabs'
import type { PRRef } from '@/types/pr'

const { reviewTab, tabBadges, proposalCount, uncoverReview } = useReviewTabs()

const props = defineProps<{
  meta: PRRef | null
  login: string
  avatarSrc?: string
  guides?: boolean
  grills?: boolean
  inbox?: boolean
  inboxCount?: number
}>()
const emit = defineEmits<{ (e: 'home'): void; (e: 'inbox'): void; (e: 'guides'): void; (e: 'grills'): void; (e: 'settings'): void; (e: 'logout'): void; (e: 'search'): void; (e: 'tour'): void }>()

const VIEWS = [
  { value: 'overview', label: 'Overview', icon: LayoutList, counted: 'unresolved reviews' },
  { value: 'conversation', label: 'Conversation', icon: MessagesSquare, counted: 'unresolved threads' },
  { value: 'files', label: 'Files', icon: FileDiff, counted: 'files not viewed' },
] as const

function viewLabel(v: (typeof VIEWS)[number]): string {
  const count = tabBadges[v.value]
  const proposed = v.value === 'conversation' ? proposalCount.value : 0
  const counts = [count && `${count} ${v.counted}`, proposed && `${proposed} proposed ${proposed === 1 ? 'reply' : 'replies'}`].filter(Boolean)
  return counts.length ? `${v.label} (${counts.join(', ')})` : v.label
}

/** Opens a review view; tapping the one on screen closes its open thread or file, back to the list. */
function openView(view: ReviewTab) {
  if (reviewTab.value !== view) reviewTab.value = view
  else if (uncoverReview.value) uncoverReview.value()
  else if (paneBack.value?.tab === view) paneBack.value.go()
}

const home = computed(() => !props.guides && !props.grills && !props.inbox)
const sections = computed(() => [
  { key: 'home', label: 'PRs', name: 'Pull requests', icon: GitPullRequest, current: home.value, badge: 0 },
  { key: 'inbox', label: 'Inbox', name: props.inboxCount ? `Inbox (${props.inboxCount} open)` : 'Inbox', icon: Inbox, current: !!props.inbox, badge: props.inboxCount ?? 0 },
  { key: 'guides', label: 'Reviews', name: 'Guided reviews', icon: Route, current: !!props.guides, badge: 0 },
  { key: 'grills', label: 'Grills', name: 'Design grills', icon: MessageCircleQuestion, current: !!props.grills, badge: 0 },
] as const)

function go(key: (typeof sections.value)[number]['key']) {
  if (key === 'home') emit('home')
  else if (key === 'inbox') emit('inbox')
  else if (key === 'guides') emit('guides')
  else emit('grills')
}

const tab = 'relative flex min-w-0 flex-1 flex-col items-center justify-center gap-0.5 rounded-md text-[0.625rem] font-medium transition-colors duration-fast'
const badge = 'absolute -top-1 left-[calc(50%+0.25rem)] min-w-4 h-4 px-1 rounded-full bg-primary text-primary-foreground text-[0.625rem] font-semibold leading-4 text-center tabular-nums'
</script>

<template>
  <nav class="shrink-0 border-t border-border bg-muted/30 pb-[env(safe-area-inset-bottom)] select-none" aria-label="App navigation">
    <div class="flex h-14 items-stretch gap-1 px-2 py-1.5">
      <template v-if="meta">
        <button
          v-for="v in VIEWS"
          :key="v.value"
          :class="[tab, reviewTab === v.value ? 'text-foreground' : 'text-muted-foreground']"
          :aria-label="viewLabel(v)"
          :aria-current="reviewTab === v.value ? 'page' : undefined"
          @click="openView(v.value)"
        >
          <span class="relative">
            <component :is="v.icon" class="size-5" aria-hidden="true" />
            <span v-if="tabBadges[v.value]" :class="badge" aria-hidden="true">{{ tabBadges[v.value] > 99 ? '99+' : tabBadges[v.value] }}</span>
            <span
              v-if="v.value === 'conversation' && proposalCount"
              class="absolute -top-1 right-[calc(50%+0.25rem)] h-4 min-w-4 rounded-full border border-info bg-background px-0.5 text-center text-[0.625rem] leading-3.5 font-semibold tabular-nums"
              aria-hidden="true"
            >{{ proposalCount > 99 ? '99+' : proposalCount }}</span>
          </span>
          {{ v.label }}
        </button>
      </template>
      <template v-else>
        <button
          v-for="s in sections"
          :key="s.key"
          :class="[tab, s.current ? 'text-foreground' : 'text-muted-foreground']"
          :aria-label="s.name"
          :aria-current="s.current ? 'page' : undefined"
          @click="go(s.key)"
        >
          <span class="relative">
            <component :is="s.icon" class="size-5" aria-hidden="true" />
            <span v-if="s.badge" :class="badge" aria-hidden="true">{{ s.badge > 99 ? '99+' : s.badge }}</span>
          </span>
          {{ s.label }}
        </button>
      </template>
      <div class="flex flex-1 items-center justify-center">
        <UserMenu :login="login" :avatar-src="avatarSrc" side="top" @settings="emit('settings')" @logout="emit('logout')">
          <DropdownMenuItem @click="emit('search')"><Search />Open a pull request…</DropdownMenuItem>
          <DropdownMenuItem @click="emit('tour')"><FileUp />Open tour…</DropdownMenuItem>
          <DropdownMenuSeparator />
        </UserMenu>
      </div>
    </div>
  </nav>
</template>
