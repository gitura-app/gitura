<template>
  <div class="flex h-full min-h-0">
    <TitleActions>
      <Button
        variant="ghost"
        size="xs"
        class="text-muted-foreground hover:text-foreground md:hidden"
        :class="filtersOpen && 'bg-accent text-foreground'"
        :aria-pressed="filtersOpen"
        :aria-label="filters.activeFilterCount.value ? `Filters, ${filters.activeFilterCount.value} changed` : 'Filters'"
        @click="filtersOpen = !filtersOpen"
      >
        <Filter class="size-3.5" />
        Filters
        <Badge v-if="filters.activeFilterCount.value" size="sm" aria-hidden="true">{{ filters.activeFilterCount.value }}</Badge>
      </Button>
      <Button
        variant="ghost"
        size="icon-xs"
        class="group/refresh text-muted-foreground hover:text-foreground"
        :disabled="refreshBlocked"
        aria-label="Refresh pull request list"
        title="Refresh pull requests"
        @click="refresh()"
      >
        <RefreshCw :class="[refreshIcon, 'size-3.5', spinning && 'animate-spin']" @animationiteration="onSpinTurn" />
      </Button>
      <SegmentedSwitch v-model="tree" :options="LAYOUTS" class="ml-1" aria-label="PR list layout" />
    </TitleActions>

    <PRListFilters :filters="filters" :items="loadedItems" :open="filtersOpen" :arriving="arriving" @typed="rowMotionOnce('cut')" />

    <!-- ── PR list ──────────────────────────────────────────────────────── -->
    <main data-vim-pane class="flex min-w-0 flex-1 flex-col" :class="filtersOpen && 'max-md:hidden'" aria-label="Pull request list">
      <PageToolbar>
        <p class="text-muted-foreground" aria-live="polite">
          <Transition enter-active-class="animate-in fade-in-0 animation-duration-base">
            <span v-if="rawResult">
              <!-- The rolling digits are for the eye; a screen reader gets the final count once. -->
              <span class="sr-only">{{ visibleItems.length }} {{ countNoun }}</span>
              <span aria-hidden="true">
                <CountUp :value="visibleItems.length" class="font-semibold text-foreground" />
                {{ countNoun }}
              </span>
              <span v-if="rawResult.incomplete_results" class="ml-1 text-warning">(incomplete)</span>
            </span>
          </Transition>
        </p>
      </PageToolbar>

      <div ref="scroller" tabindex="-1" class="flex min-h-0 flex-1 flex-col overflow-y-auto outline-none" @scroll.passive="listScroll = ($event.target as HTMLElement).scrollTop">
        <!-- Without a list the error fills the pane; over a list it opens by height so the rows glide. -->
        <Transition v-bind="collapse">
          <div v-if="errorMsg" :class="[collapsible, rawResult ? 'border-b border-border' : 'flex-1']">
            <div class="flex min-h-0">
              <PageState
                title="Could not load pull requests"
                :error="errorText"
                :busy="loading"
                :wait="waitSeconds ? waitLabel : undefined"
                @retry="refresh()"
              />
            </div>
          </div>
        </Transition>

        <div class="group/list relative flex flex-col" :class="rawResult && 'flex-1'" @pointermove.passive="trackPointer" @pointerleave="forgetPointer">
          <!-- A refresh keeps the current content, dimmed once the wait is real -->
          <div class="flex flex-1 flex-col transition-opacity" :class="loading && rawResult && 'opacity-60 delay-200'">
            <Transition
              :css="rowMotion !== 'cut'"
              enter-active-class="animate-in fade-in-0 zoom-in-95 animation-duration-slower ease-spring"
              leave-active-class="absolute inset-x-0 top-0 animate-none! transition-opacity duration-fast delay-0!"
              leave-to-class="opacity-0!"
              @before-leave="freezeOpacity"
            >
              <!-- Skeleton: first load only, and only once the wait is real -->
              <div
                v-if="!rawResult && loading && !errorMsg"
                key="skeleton"
                class="divide-y divide-border border-b border-border animate-in fade-in-0 animation-duration-base delay-200 fill-mode-backwards"
                aria-label="Loading pull requests"
              >
                <div v-for="n in 6" :key="n" class="flex items-start gap-3 px-4 py-3" :style="{ '--i': n }">
                  <Skeleton :class="[wave, 'h-4 w-4 mt-0.5 shrink-0 rounded-full']" />
                  <div class="flex-1">
                    <Skeleton :class="[wave, 'h-4 w-3/4 my-0.5']" />
                    <Skeleton :class="[wave, 'h-3 w-1/2 mt-2 mb-0.5']" />
                  </div>
                </div>
              </div>

              <!-- Empty: no PRs at all, or none matching the active filters -->
              <PageState
                v-else-if="rawResult && visibleItems.length === 0"
                :key="filters.hasActiveFilters.value ? 'no-match' : 'empty'"
                :icon="filters.hasActiveFilters.value ? Filter : GitPullRequest"
              >
                <template v-if="filters.hasActiveFilters.value">
                  <p>No pull requests match the current filters.</p>
                  <Button variant="ghost" size="sm" @click="filters.clearAllFilters()">
                    Clear filters
                  </Button>
                </template>
                <template v-else>
                  <p>No open pull requests found.</p>
                  <Button
                    size="lg"
                    variant="outline"
                    class="group/refresh"
                    :disabled="refreshBlocked"
                    @click="refresh()"
                  >
                    <RefreshCw :class="[refreshIcon, 'mr-2', spinning && 'animate-spin']" @animationiteration="onSpinTurn" />
                    Refresh pull requests
                  </Button>
                </template>
              </PageState>

              <!-- PR rows -->
              <TransitionGroup
                v-else-if="visibleItems.length > 0"
                key="rows"
                ref="rowsEl"
                tag="ul"
                v-bind="rowMotionProps"
                class="relative divide-y divide-border overflow-hidden border-b border-border transition-[height] ease-in-out"
                role="list"
                @transitionend.self="rowsHeightDone"
                @animationend.self="rowsFadeDone"
              >
                <PRListRow
                  v-for="({ pr, depth, parent }, i) in rows"
                  :key="pr.html_url"
                  :pr="pr"
                  :depth="depth"
                  :parent="parent"
                  :index="i"
                  :arriving="arriving"
                  :changed="changedRows.has(pr.html_url)"
                  :menu-active="menuOpen && menuPR === pr"
                  :status="statuses.get(prMapKey(pr))"
                  :proposals="proposalCounts.get(prMapKey(pr))"
                  @open="openPR(pr)"
                  @ignore="openIgnoreMenu(pr, $event)"
                  @ring-done="changedRows.delete(pr.html_url)"
                />
              </TransitionGroup>
            </Transition>
          </div>
          <!-- One sweep per turn, again for as long as the reload is still running. -->
          <div
            v-if="sheen"
            :key="sheen"
            aria-hidden="true"
            class="pointer-events-none absolute inset-0 z-20 wow-sheen"
            @animationend="sheen = loading ? sheen + 1 : 0"
          />
        </div>
      </div>
    </main>

    <!-- One menu for every row, anchored to the row's button: a menu root per row costs too much on a long list. -->
    <DropdownMenu v-model:open="menuOpen">
      <DropdownMenuContent v-if="menuPR" :reference="menuAnchor ?? undefined" align="end" class="w-56" @close-auto-focus.prevent="restoreFocus">
        <DropdownMenuItem @select="ignore(prKey(menuPR))">Ignore this pull request</DropdownMenuItem>
        <DropdownMenuItem @select="ignore(`${menuPR.owner}/${menuPR.repo}`)">Ignore {{ menuPR.owner }}/{{ menuPR.repo }}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </div>
</template>

<script setup lang="ts">
import { errorMessage } from '@/lib/utils'
import { ref, computed, nextTick, onMounted, onActivated, onDeactivated, watch } from 'vue'
import { useIntervalFn, useTimeoutFn } from '@vueuse/core'
import { RefreshCw, GitPullRequest, Filter } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem } from '@/components/ui/dropdown-menu'
import { ignorePR, isIgnoredPR, loadIgnoredPRs, unignorePR } from '@/composables/useIgnoredPRs'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Skeleton } from '@/components/ui/skeleton'
import CountUp from '@/components/motion/CountUp.vue'
import { PageState, PageToolbar, SegmentedSwitch, TitleActions } from '@/components/layout'
import { collapse, collapsible } from '@/components/motion/motion'
import { reducedMotion } from '@/components/motion/wow'
import PRListFilters from '@/components/pr/PRListFilters.vue'
import PRListRow from '@/components/pr/PRListRow.vue'
import { usePRFilters } from '@/composables/usePRFilters'
import { useRefreshKey } from '@/composables/useRefreshKey'
import { useRowMotion } from '@/composables/useRowMotion'
import { useRowStatuses } from '@/composables/useRowStatuses'
import { useProposalCounts } from '@/composables/useProposals'
import { toggleRef } from '@/composables/useToggles'
import { usePaneBack } from '@/composables/useMobile'
import { ListOpenPRs } from '@/api/pr'
import type * as model from '@/types/model'
import type { PRRef } from '@/types/pr'
import { myOpenPRs } from '@/lib/pr/prQuery'
import { prKey, prMapKey } from '@/lib/pr/prKey'
import { prTree, type PRTreeRow } from '@/lib/pr/prTree'

const props = defineProps<{
  /** Latest PR data seen in the review view, by prMapKey; overrides search results until search catches up. */
  prUpdates?: Map<string, PRRef>
}>()

const emit = defineEmits<{
  (e: 'open-review', item: PRRef): void
}>()

const tree = toggleRef('pr_list_tree')
/** On a phone the filters replace the list while open. */
const filtersOpen = ref(false)
usePaneBack(() => filtersOpen.value, 'Back to pull requests', () => (filtersOpen.value = false))
const LAYOUTS = [{ value: false, label: 'List' }, { value: true, label: 'Tree' }]

// ── State ─────────────────────────────────────────────────────────────────────

// Starts true so the first paint is the loading state, not the empty one.
const loading = ref(true)
const errorMsg = ref<string | null>(null)
const rateLimitReset = ref<string | null>(null)

/** Raw unfiltered result from the backend (involves: query). */
const rawResult = ref<model.PRListResult | null>(null)
const errorText = computed<string>(() => {
  if (rateLimitReset.value) return `GitHub rate limit reached. Resets at ${formatReset(rateLimitReset.value)}.`
  if (errorMsg.value?.toLowerCase().includes('github service unavailable')) return 'GitHub is temporarily unavailable. This is usually transient.'
  return errorMsg.value ?? ''
})

// The client refuses calls until the reset anyway, so a refresh before it would only repeat the error.
const now = ref(Date.now())
const clock = useIntervalFn(() => (now.value = Date.now()), 1000, { immediate: false })
watch(rateLimitReset, (reset) => {
  now.value = Date.now()
  if (reset) clock.resume()
  else clock.pause()
})
const waitSeconds = computed(() =>
  rateLimitReset.value ? Math.max(0, Math.ceil((Date.parse(rateLimitReset.value) - now.value) / 1000)) : 0,
)
const waitLabel = computed(() => `${Math.floor(waitSeconds.value / 60)}:${String(waitSeconds.value % 60).padStart(2, '0')}`)
const refreshBlocked = computed(() => loading.value || waitSeconds.value > 0)
/** When the list last loaded; returning to the page within listFreshMs reuses it, since GitHub allows 30 searches a minute. */
let fetchedAt = 0
const listFreshMs = 60_000

// The refresh icon finishes its turn after the answer arrives, so it never snaps back mid-rotation.
const spinning = ref(true)
watch(loading, (on) => { if (on) spinning.value = true })
function onSpinTurn(): void {
  if (!loading.value) spinning.value = false
}

// ── Showpiece moments ─────────────────────────────────────────────────────────
// Each is a flag that lasts as long as its animation: a keyframe class left on an element would replay every time KeepAlive re-attaches the page.

/** The entrance: rows and sidebar groups cascade in. */
const arriving = ref(false)
const { start: endArrival } = useTimeoutFn(() => { arriving.value = false }, 1400, { immediate: false })
/** Counts the sweeps of the current reload; 0 when none is running. */
const sheen = ref(0)
let attached = true

function refresh(): void {
  void fetchPRs(false, true)
}
useRefreshKey(() => { if (!refreshBlocked.value) refresh() }, () => attached)

const refreshIcon = 'transition-[rotate,scale] duration-slower ease-spring group-hover/refresh:rotate-180 group-active/refresh:scale-75'
/** The skeleton's accent sweep runs down the rows as a wave. */
const wave = '[animation-delay:calc(var(--i)*120ms)]'

/** Rows that are new, or whose title, draft state or update time changed, in the last refresh; a ring bursts from each once. */
const changedRows = ref(new Set<string>())

// ── Filters composable ────────────────────────────────────────────────────────

// fetchPRs is referenced before its definition; hoisting is fine in JS modules.
const filters = usePRFilters(fetchPRs)

// ── Derived: client-side filtered items ──────────────────────────────────────

/** The loaded PRs the user hasn't ignored, with review-view updates applied, before the filters. */
const loadedItems = computed<model.PRListItem[]>(() => {
  const items = rawResult.value?.items?.filter((pr) => !isIgnoredPR(pr)) ?? []
  const updates = props.prUpdates
  return !updates?.size ? items : items.flatMap((pr) => {
    const update = updates.get(prMapKey(pr))
    if (!update) return [pr]
    if (isClosed(update)) return []
    return [{ ...pr, title: update.title, is_draft: update.is_draft ?? pr.is_draft }]
  })
})
/**
 * Applies all active client-side filters (involvement toggles, repo, org,
 * author, date) to the loaded PRs. Recomputes instantly on any filter change.
 */
const visibleItems = computed<model.PRListItem[]>(() => filters.applyFilters(loadedItems.value))

const { statuses, renew: renewStatuses } = useRowStatuses(visibleItems)
const proposalCounts = useProposalCounts()

const rows = computed<PRTreeRow[]>(() => (tree.value ? prTree(visibleItems.value, loadedItems.value) : visibleItems.value.map((pr) => ({ pr, depth: 0 }))))

const countNoun = computed(() => (visibleItems.value.length === 1 ? 'pull request' : 'pull requests'))

const { rowMotion, rowMotionProps, rowMotionOnce, rowsEl, freezeOpacity, rowsHeightDone, rowsFadeDone, trackPointer, forgetPointer } = useRowMotion(visibleItems)

// ── Data fetching ─────────────────────────────────────────────────────────────

/**
 * Fetch all open PRs involving the user (single involves: query).
 * All filters except include_drafts are applied client-side after this call.
 * Uses requestId to discard stale responses from superseded requests (CHK010/CHK011).
 * `entrance` replays the cascade the first answer gets (the refresh buttons).
 */
async function fetchPRs(background = false, entrance = false): Promise<void> {
  const thisId = filters.requestId.value

  loading.value = !background
  if (!background && rawResult.value && !reducedMotion()) sheen.value ||= 1

  try {
    // Only include_drafts is meaningful server-side; other filter fields are ignored.
    const res = await ListOpenPRs(filters.toFilters())

    if (thisId !== filters.requestId.value) return

    // A failed refresh carries no items; what is on screen stays.
    if (!res.error) {
      fetchedAt = Date.now()
      const before = new Map(rawResult.value?.items?.map((pr) => [pr.html_url, pr]))
      const changed = (before.size ? res.items ?? [] : []).filter((pr) => {
        const old = before.get(pr.html_url)
        return !old || old.title !== pr.title || old.is_draft !== pr.is_draft || old.updated_at !== pr.updated_at
      })
      // A list that changed wholesale has nothing to point at, and that many rings at once drop frames.
      changedRows.value = new Set(changed.length <= 15 ? changed.map((pr) => pr.html_url) : [])
      if (background) rowMotionOnce('settle')
      if (!background && (entrance || !rawResult.value) && attached && !reducedMotion()) {
        arriving.value = true
        endArrival()
      }
      renewStatuses()
      rawResult.value = res
      myOpenPRs.value = res.items ?? []
      // GitHub's search index lags edits and merges; drop an update once search reflects it.
      const returned = new Map(res.items?.map((pr) => [prMapKey(pr), pr]))
      props.prUpdates?.forEach((update, key) => {
        const pr = returned.get(key)
        if (!pr || (!isClosed(update) && pr.title === update.title && pr.is_draft === (update.is_draft ?? pr.is_draft))) {
          props.prUpdates?.delete(key)
        }
      })
    }

    // The previous error stays on screen until the retry answers.
    errorMsg.value = res.error || null
    rateLimitReset.value = res.rate_limit_reset || null
  } catch (e) {
    if (thisId !== filters.requestId.value) return
    errorMsg.value = errorMessage(e)
    rateLimitReset.value = null
  } finally {
    if (thisId === filters.requestId.value) {
      loading.value = false
    }
  }
}

function isClosed(pr: PRRef): boolean {
  return !!pr.state && pr.state !== 'open'
}

// ── Navigation ────────────────────────────────────────────────────────────────

function openPR(pr: model.PRListItem): void {
  emit('open-review', {
    owner: pr.owner,
    repo: pr.repo,
    number: pr.number,
    title: pr.title,
    state: 'open',
    is_draft: pr.is_draft,
    html_url: pr.html_url,
  })
}

const menuOpen = ref(false)
const menuPR = ref<model.PRListItem | null>(null)
const menuAnchor = ref<HTMLElement | null>(null)
let menuRow = 0

function openIgnoreMenu(pr: model.PRListItem, anchor: HTMLElement): void {
  menuPR.value = pr
  menuAnchor.value = anchor
  menuRow = rows.value.findIndex((r) => r.pr === pr)
  menuOpen.value = true
}

/** Back to the menu's button, or, when ignoring took its row away, to the row now in its place or the emptied list. */
function restoreFocus(): void {
  void nextTick(() => {
    if (rows.value.some((r) => r.pr === menuPR.value)) {
      menuAnchor.value?.focus()
      return
    }
    const row = rows.value[Math.min(menuRow, rows.value.length - 1)]
    const next = row && scroller.value?.querySelector<HTMLElement>(`[data-pr-key="${CSS.escape(prKey(row.pr))}"] [data-vim-item]`)
    const target = next || scroller.value
    target?.focus()
  })
}

// Undo is offered once the ignore is saved: undoing a refused one would remove an entry another window saved.
async function ignore(entry: string): Promise<void> {
  if (await ignorePR(entry)) toast(`${entry} is hidden from the list.`, { action: { label: 'Undo', onClick: () => void unignorePR(entry) } })
}

function formatReset(reset: string): string {
  return new Date(reset).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
}

// ── Lifecycle ─────────────────────────────────────────────────────────────────

onMounted(() => {
  void loadIgnoredPRs()
  void fetchPRs()
})

// The list scrolls inside the page, which App's scroll restore doesn't reach, and a detached page loses its position.
const scroller = ref<HTMLElement | null>(null)
let listScroll = 0

// KeepAlive also fires onActivated on first mount, which onMounted already covers.
let activatedOnce = false
onActivated(() => {
  now.value = Date.now()
  if (scroller.value) scroller.value.scrollTop = listScroll
  if (activatedOnce) void loadIgnoredPRs()
  if (activatedOnce && !waitSeconds.value && Date.now() - fetchedAt >= listFreshMs) void fetchPRs(true)
  activatedOnce = true
  attached = true
})

onDeactivated(() => {
  attached = false
  arriving.value = false
  sheen.value = 0
  changedRows.value = new Set()
})
</script>
