<script setup lang="ts">
// While reviewing, the rail also switches the review view.
import { computed } from 'vue'
import { FileDiff, FileUp, FolderGit2, GitPullRequest, Inbox, LayoutList, MessageCircleQuestion, MessagesSquare, Plus, Route, Search } from '@lucide/vue'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import logoUrl from '@/assets/images/logo.svg'
import UserMenu from './UserMenu.vue'
import { useReviewTabs } from '@/composables/useReviewTabs'
import { serverBuild } from '@/lib/platform/serverBuild'
import type { PRRef } from '@/types/pr'

const { reviewTab, tabBadges, proposalCount } = useReviewTabs()
// The server build never reads its own disk for a user, so it has no local reviews.
const local = !serverBuild()

const props = defineProps<{
  meta: PRRef | null
  login: string
  avatarSrc?: string
  focused?: boolean
  searchShortcut?: string
  guides?: boolean
  hasGuides?: boolean
  grills?: boolean
  hasGrills?: boolean
  inbox?: boolean
  /** Inbox items waiting on the user, for the badge. */
  inboxCount?: number
}>()
const emit = defineEmits<{ (e: 'home'): void; (e: 'inbox'): void; (e: 'guides'): void; (e: 'grills'): void; (e: 'settings'): void; (e: 'logout'): void; (e: 'search'): void; (e: 'local'): void; (e: 'tour'): void }>()

const VIEWS = [
  { value: 'overview', label: 'Overview', icon: LayoutList, counted: 'unresolved reviews' },
  { value: 'conversation', label: 'Conversation', icon: MessagesSquare, counted: 'unresolved threads' },
  { value: 'files', label: 'Files changed', icon: FileDiff, counted: 'files not viewed' },
] as const

function viewLabel(v: (typeof VIEWS)[number]): string {
  const count = tabBadges[v.value]
  const proposed = v.value === 'conversation' ? proposalCount.value : 0
  const counts = [count && `${count} ${v.counted}`, proposed && `${proposed} proposed ${proposed === 1 ? 'reply' : 'replies'}`].filter(Boolean)
  return counts.length ? `${v.label} (${counts.join(', ')})` : v.label
}

// Guided reviews, design grills and the inbox stay out of the way until there is something in them.
const showGuides = computed(() => props.hasGuides || props.guides)
const showGrills = computed(() => props.hasGrills || props.grills)
const showInbox = computed(() => !!props.inboxCount || props.inbox)

// Where the selection highlight sits: on "Pull requests", "Inbox", "Guided reviews" or "Design grills", or on the active
// view below the divider (h-9 buttons, gap-1). Keep in step with the order of the buttons below.
const selectionY = computed(() => {
  const inboxSlot = Number(showInbox.value)
  const guidesSlot = Number(showGuides.value)
  if (!props.meta) return `${(props.grills ? 1 + inboxSlot + guidesSlot : props.guides ? 1 + inboxSlot : props.inbox ? 1 : 0) * 2.5}rem`
  const views = `${VIEWS.findIndex((v) => v.value === reviewTab.value)} * 2.5rem`
  return props.focused ? `calc(${views})` : `calc(${views} + ${(1 + inboxSlot + guidesSlot + Number(showGrills.value)) * 2.5 + 0.75}rem + 1px)`
})
const home = computed(() => !props.meta && !props.guides && !props.grills && !props.inbox)
const inboxLabel = computed(() => (props.inboxCount ? `Inbox (${props.inboxCount} open)` : 'Inbox'))

const item = 'group relative grid place-items-center h-9 w-9 rounded-md wow-pop'
const icon = 'h-4 w-4 transition-transform duration-slow ease-spring group-active:scale-60'
const idle = 'text-muted-foreground hover:bg-accent hover:text-foreground'
</script>

<template>
  <nav data-vim-pane class="w-12 border-r border-border flex flex-col items-center shrink-0 bg-muted/30 select-none" aria-label="App navigation">
    <!-- The --i of the rail's items start late, so they still land one by one after the sign-in reveal has reached the rail. -->
    <div class="h-10 w-full grid place-items-center wow-pop" :style="{ '--i': 4 }" style="--wails-draggable: drag">
      <img
        :src="logoUrl"
        alt="gitura"
        class="h-6 w-6 transition-[rotate,scale,filter] duration-show ease-spring hover:rotate-[360deg] hover:scale-125 hover:drop-shadow-[0_0_0.5rem_var(--color-wow-1)]"
        draggable="false"
      />
    </div>
    <DropdownMenu v-if="!focused">
      <DropdownMenuTrigger data-vim-item :class="[item, idle, 'mt-1']" :style="{ '--i': 5 }" aria-label="Start a review" title="Start a review">
        <Plus :class="icon" />
      </DropdownMenuTrigger>
      <DropdownMenuContent side="right" align="start" class="w-52">
        <DropdownMenuItem v-if="local" class="wow-rise" @click="emit('local')"><FolderGit2 />Review local changes…</DropdownMenuItem>
        <DropdownMenuItem class="wow-rise" :style="{ '--i': local ? 1 : 0 }" @click="emit('tour')"><FileUp />Open tour…</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
    <button
      v-if="!focused"
      data-vim-item
      :class="[item, idle, 'mt-1']"
      :style="{ '--i': 6 }"
      aria-label="Open a pull request"
      aria-haspopup="dialog"
      :title="searchShortcut ? `Open a pull request (${searchShortcut})` : 'Open a pull request'"
      :aria-keyshortcuts="searchShortcut?.replace('Ctrl', 'Control') || undefined"
      @click="emit('search')"
    ><Search :class="icon" /></button>
    <div v-if="!focused" class="h-px w-6 bg-border mt-2 mb-1 wow-pop" :style="{ '--i': 6 }" />
    <div class="relative flex flex-col items-center gap-1 mt-1">
      <div
        v-if="meta || !focused"
        class="absolute top-0 left-0 h-9 w-9 rounded-md bg-accent transition-transform duration-slower ease-spring"
        :style="{ transform: `translateY(${selectionY})` }"
        aria-hidden="true"
      >
        <!-- Rebuilt on every move, so the glow flares while the highlight travels and dies away once it has landed. -->
        <span
          :key="selectionY"
          class="absolute inset-0 rounded-md [[data-effects=off]_&]:hidden bg-wow-1/30 shadow-[0_0_0.75rem_0.125rem_var(--color-wow-1)] ring-1 ring-wow-2 animate-out fade-out-0 fill-mode-forwards animation-duration-show ease-in"
        />
      </div>
      <button
        v-if="!focused"
        data-vim-item
        :class="[item, home ? 'text-foreground' : idle]"
        :style="{ '--i': 7 }"
        aria-label="Pull requests"
        :aria-current="home ? 'page' : undefined"
        title="Pull requests"
        @click="emit('home')"
      ><GitPullRequest :class="icon" /></button>
      <!-- Second: its badge is work waiting on the user, while guided reviews and grills mostly open when an agent starts one. -->
      <button
        v-if="!focused && showInbox"
        data-vim-item
        :class="[item, inbox && !meta ? 'text-foreground' : idle]"
        :style="{ '--i': 8 }"
        :aria-label="inboxLabel"
        :aria-current="inbox && !meta ? 'page' : undefined"
        :title="inboxLabel"
        @click="emit('inbox')"
      >
        <Inbox :class="icon" />
        <Transition
          enter-active-class="wow-pop"
          leave-active-class="animate-out fade-out-0 zoom-out-75 ease-out animation-duration-faster"
        >
          <span
            v-if="inboxCount"
            :key="Math.min(inboxCount, 100)"
            :style="{ '--i': 0 }"
            class="absolute -top-0.5 -right-0.5 min-w-4 h-4 px-1 rounded-full bg-primary text-primary-foreground text-[0.625rem] font-semibold leading-4 text-center tabular-nums"
            aria-hidden="true"
          >{{ inboxCount > 99 ? '99+' : inboxCount }}</span>
        </Transition>
      </button>
      <button
        v-if="!focused && showGuides"
        data-vim-item
        :class="[item, guides && !meta ? 'text-foreground' : idle]"
        :style="{ '--i': 9 }"
        aria-label="Guided reviews"
        :aria-current="guides && !meta ? 'page' : undefined"
        title="Guided reviews"
        @click="emit('guides')"
      ><Route :class="icon" /></button>
      <button
        v-if="!focused && showGrills"
        data-vim-item
        :class="[item, grills && !meta ? 'text-foreground' : idle]"
        :style="{ '--i': 10 }"
        aria-label="Design grills"
        :aria-current="grills && !meta ? 'page' : undefined"
        title="Design grills"
        @click="emit('grills')"
      ><MessageCircleQuestion :class="icon" /></button>
      <Transition
        enter-active-class="animate-in fade-in-0 slide-in-from-top-1"
        leave-active-class="animate-out fade-out-0 slide-out-to-top-1 animation-duration-fast"
      >
        <div v-if="meta" class="flex flex-col items-center gap-1">
          <div v-if="!focused" class="h-px w-6 bg-border my-1" />
          <button
            v-for="(v, i) in VIEWS"
            :key="v.value"
            data-vim-item
            :class="[item, reviewTab === v.value ? 'text-foreground' : idle]"
            :style="{ '--i': i * 2 }"
            :aria-label="viewLabel(v)"
            :aria-current="reviewTab === v.value ? 'page' : undefined"
            :title="viewLabel(v)"
            @click="reviewTab = v.value"
          >
            <component :is="v.icon" :class="icon" />
            <!-- Keyed on what it shows, so a changed count pops in as a new badge, without the delay --i gives its button. -->
            <Transition
              enter-active-class="wow-pop"
              leave-active-class="animate-out fade-out-0 zoom-out-75 ease-out animation-duration-faster"
            >
              <span
                v-if="tabBadges[v.value]"
                :key="Math.min(tabBadges[v.value], 100)"
                :style="{ '--i': 0 }"
                class="absolute -top-0.5 -right-0.5 min-w-4 h-4 px-1 rounded-full bg-primary text-primary-foreground text-[0.625rem] font-semibold leading-4 text-center tabular-nums"
                aria-hidden="true"
              >{{ tabBadges[v.value] > 99 ? '99+' : tabBadges[v.value] }}</span>
            </Transition>
            <Transition
              enter-active-class="wow-pop"
              leave-active-class="animate-out fade-out-0 zoom-out-75 ease-out animation-duration-faster"
            >
              <span
                v-if="v.value === 'conversation' && proposalCount"
                :key="Math.min(proposalCount, 100)"
                :style="{ '--i': 0 }"
                class="absolute -bottom-0.5 -left-0.5 h-4 min-w-4 rounded-full border border-info bg-background px-0.5 text-center text-[0.625rem] leading-3.5 font-semibold tabular-nums"
                aria-hidden="true"
              >{{ proposalCount > 99 ? '99+' : proposalCount }}</span>
            </Transition>
          </button>
        </div>
      </Transition>
    </div>
    <div class="flex-1" />
    <div class="pb-3 wow-pop" :style="{ '--i': 11 }">
      <UserMenu :login="login" :avatar-src="avatarSrc" @settings="emit('settings')" @logout="emit('logout')" />
    </div>
  </nav>
</template>
