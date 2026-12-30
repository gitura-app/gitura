<script setup lang="ts">
import { computed, ref } from 'vue'
import type * as model from '@/types/model'
import PlainMarkdownBody from '@/components/markdown/PlainMarkdownBody.vue'
import EditableComment from '@/components/comment/EditableComment.vue'
import { copyText } from '@/lib/platform/openExternal'
import { toast } from 'vue-sonner'
import { ArrowLeft, ChevronRight, Copy } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { useAvatarFallback } from '@/composables/useAvatarFallback'
import { taskToggler } from '@/lib/markdown/taskList'
import { collapse, collapsible, crossfade } from '@/components/motion/motion'
import CountUp from '@/components/motion/CountUp.vue'
import { EmptyNote, PageState, SegmentedSwitch } from '@/components/layout'
import DrawnCheck from '@/components/comment/DrawnCheck.vue'
import GuideVerdictIcon from '@/components/guide/GuideVerdictIcon.vue'
import PRTimelinePanel from '@/components/pr/PRTimelinePanel.vue'
import PRChecks from '@/components/pr/PRChecks.vue'
import PRCheckList from '@/components/pr/PRCheckList.vue'
import Reveal from '@/components/motion/Reveal.vue'
import SplitRunButton from '@/components/run/SplitRunButton.vue'
import { commands } from '@/composables/useCommands'
import { prInput, reviewInput } from '@/lib/runInput'
import { formatDateTime } from '@/lib/time'
import { checksLabel } from '@/lib/pr/checks'
import { reviewState } from '@/lib/pr/timeline'
import { useReviewPR } from '@/composables/useReviewTarget'

const props = defineProps<{
  overview: model.PROverviewDTO | null
  timeline: model.PRTimelineDTO | null
  threads: model.CommentThreadDTO[]
  checks?: model.PRChecks
  /** Why there is no overview. */
  error?: string
  /** Why there is no timeline. */
  timelineError?: string
}>()
const emit = defineEmits<{
  (e: 'ran'): void
  (e: 'retry'): void
  (e: 'retry-timeline'): void
}>()
const pr = useReviewPR()
const cmds = computed(() => commands.value ?? [])
// Stays visible while its own menu is open, when the pointer has left the card.
const hoverRunClass = 'opacity-0 transition-opacity duration-faster group-hover/edit:opacity-100 max-md:opacity-100 group-hover/edit:duration-0 focus-within:opacity-100 focus-within:duration-0 has-[[data-state=open]]:opacity-100'
const showResolvedReviews = defineModel<boolean>('showResolvedReviews', { default: false })
const mode = defineModel<'details' | 'timeline'>('mode', { default: 'details' })
const MODES = [{ value: 'details', label: 'Details' }, { value: 'timeline', label: 'Timeline' }] as const
const REVIEW_FILTERS = [{ value: false, label: 'Unresolved' }, { value: true, label: 'All' }]

const { avatarSrc, handleAvatarError, avatarInitial } = useAvatarFallback()

const visibleGeneralComments = computed(() => props.overview?.general_comments ?? [])

const visibleReviews = computed(() => props.overview?.reviews ?? [])
// Reviews still waiting on unresolved conversations go above general comments.
const hasOpenReview = computed(() => visibleReviews.value.some((r) => r.has_threads && !r.all_threads_resolved))

const sectionOrder = computed(() => (hasOpenReview.value ? ['reviews', 'general'] : ['general', 'reviews']))
const reviewTotal = computed(() => Object.keys(props.overview?.review_numbers ?? {}).length)

// Left on, the opening cascade would replay on every return to this tab: it goes once it has started on screen.
const cascade = ref(true)
function cascadeStarted(): void {
  setTimeout(() => { cascade.value = false }, 2200)
}

function cardIndex(section: string, index: number): number {
  const [first] = sectionOrder.value
  const before = section === first ? 0 : first === 'general' ? visibleGeneralComments.value.length : visibleReviews.value.length
  return 2 + before + index
}

/** A card that arrives later (a submitted review, a new comment) is swept by light, and its state badge bursts a ring. */
function celebrateNew(wrapper: Element): void {
  const effects: [Element | null, string][] = [[wrapper.querySelector('[data-slot="card"]'), 'wow-sheen'], [wrapper.querySelector('[data-burst]'), 'wow-ring']]
  for (const [el, effect] of effects) {
    el?.classList.add(effect)
    setTimeout(() => el?.classList.remove(effect), 1200)
  }
}

// Off-screen cards skip rendering and stand in at their last rendered height, or 320px before they were ever rendered.
const cardClass = 'relative gap-4 py-4 shadow-none [content-visibility:auto] [contain-intrinsic-size:auto_320px]'
// A card that is opening is clipped, which counts as off-screen: it would open to 320px and then snap to its real height.
const cardCollapse = { ...collapse, enterActiveClass: `${collapse.enterActiveClass} **:[content-visibility:visible]!` }

const surfaceClass = 'rounded-lg bg-muted/30 px-4 py-3'

const avatarFallbackClass = 'inline-flex h-7 w-7 items-center justify-center rounded-full bg-muted text-xs font-semibold text-muted-foreground'

function labelStyle(color: string): Record<string, string> {
  const hex = color.replace(/^#/, '')
  // Pick whichever text colour has the higher WCAG contrast against the label colour.
  const channel = (i: number) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  const luminance = 0.2126 * channel(0) + 0.7152 * channel(2) + 0.0722 * channel(4)
  const DARK_TEXT_LUMINANCE = 0.016 // #1f2328
  const whiteContrast = 1.05 / (luminance + 0.05)
  const darkContrast = (luminance + 0.05) / (DARK_TEXT_LUMINANCE + 0.05)
  return { backgroundColor: `#${hex}`, color: whiteContrast >= darkContrast ? '#fff' : '#1f2328' }
}

function reviewLabel(review: model.ReviewDTO): string {
  const number = props.overview?.review_numbers?.[`${review.review_id}`]
  return number ? `Review ${number}` : 'Review'
}

function avatarKey(prefix: string, id: number): string {
  return `${prefix}:${id}`
}

const hasChecks = computed(() => !!props.checks && props.checks.state !== 'none')
// Failures open the list by themselves; once the user has toggled it, it stays as they left it.
const checksToggled = ref<boolean | null>(null)
const checksOpen = computed(() => checksToggled.value ?? !!props.checks?.failed)

const hasBranches = computed(() => !!(props.overview?.summary.base_branch && props.overview.summary.head_branch))

// A fork's head is labelled owner:branch like on GitHub, but only the branch name is copied.
function branches(summary: model.PullRequestSummary): { role: 'base' | 'head'; name: string; label: string }[] {
  // owner keeps the casing the user typed to open the PR; logins are case-insensitive.
  const fork = summary.head_owner && summary.head_owner.toLowerCase() !== summary.owner.toLowerCase()
  return [
    { role: 'base', name: summary.base_branch, label: summary.base_branch },
    { role: 'head', name: summary.head_branch, label: fork ? `${summary.head_owner}:${summary.head_branch}` : summary.head_branch },
  ]
}

async function copyBranch(name: string): Promise<void> {
  try {
    await copyText(name)
    toast(`Copied ${name}`)
  } catch {
    toast.error('Could not copy to the clipboard')
  }
}
</script>

<template>
  <div class="grid grid-cols-1 grid-rows-1">
    <Transition
      enter-active-class="transition-[opacity,translate] duration-slow"
      enter-from-class="opacity-0 translate-y-1.5"
      leave-active-class="transition-opacity duration-base"
      leave-to-class="opacity-0"
    >
      <PageState
        v-if="!overview"
        class="[grid-area:1/1]"
        title="Could not load the overview"
        :error="error"
        loading="Loading overview…"
        @retry="emit('retry')"
      />

      <div v-else class="[grid-area:1/1] min-h-0 overflow-y-auto" @animationstart.once="cascadeStarted">
        <!-- The two sections trade places when the last open conversation is resolved; they glide instead of jumping. -->
        <TransitionGroup tag="div" class="mx-auto flex w-full max-w-4xl flex-col gap-4 p-4 max-md:break-words" move-class="transition-transform duration-slow ease-in-out">
          <Card key="description" class="relative shadow-none" :class="cascade && 'card-in'">
            <CardContent>
              <div v-if="hasBranches || overview.summary.labels?.length || cmds.length" class="mb-3 flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
                <div
                  v-if="hasBranches"
                  class="flex min-w-0 flex-wrap items-center gap-1.5 text-xs text-muted-foreground"
                  role="group"
                  aria-label="Branches"
                >
                  <!-- Keeps the arrow with the head branch when the row wraps. -->
                  <span v-for="(branch, i) in branches(overview.summary)" :key="branch.role" class="inline-flex min-w-0 max-w-full items-center gap-1.5">
                    <ArrowLeft v-if="i" class="size-3.5 shrink-0" aria-hidden="true" />
                    <Button
                      variant="secondary"
                      size="2xs"
                      class="min-w-0 max-w-full shrink gap-1 px-2 font-mono font-normal"
                      :aria-label="`Copy ${branch.role} branch ${branch.label}`"
                      :title="`Copy ${branch.name}`"
                      @click="copyBranch(branch.name)"
                    >
                      <span class="truncate">{{ branch.label }}</span>
                      <Copy class="size-3 shrink-0 text-muted-foreground" aria-hidden="true" />
                    </Button>
                  </span>
                </div>
                <div class="ml-auto flex flex-wrap items-center gap-x-4 gap-y-2">
                  <ul v-if="overview.summary.labels?.length" class="labels flex flex-wrap gap-1.5" aria-label="Labels">
                    <li
                      v-for="label in overview.summary.labels"
                      :key="label.name"
                      :title="label.description || undefined"
                      class="rounded-full px-2 py-0.5 text-xs font-medium"
                      :class="cascade && 'pop-late'"
                      :style="labelStyle(label.color)"
                    >{{ label.name }}</li>
                  </ul>
                  <SplitRunButton
                    :commands="cmds"
                    kind="pr"
                    :input="prInput(overview, threads)"
                    label="Run PR"
                    @ran="emit('ran')"
                  />
                </div>
              </div>
              <div v-if="overview.summary.body">
                <PlainMarkdownBody
                  :content="overview.summary.body"
                  :baseURL="overview.summary.html_url"
                  :repo-owner="overview.summary.head_owner || overview.summary.owner"
                  :repo-name="overview.summary.head_repo || overview.summary.repo"
                  :repo-ref="overview.summary.head_sha"
                  :toggle-task="taskToggler(pr, 'pr_body', 0, overview.summary)"
                />
              </div>
              <p v-else class="text-sm text-muted-foreground">No pull request description.</p>
            </CardContent>
          </Card>

          <!-- Checks answer after the overview does, and glide in; closed, the margin takes back the column's gap. -->
          <Reveal key="checks" axis="y" :open="hasChecks" :class="!hasChecks && '-mt-4'">
            <section v-if="checks" class="rounded-xl border border-border text-sm" aria-label="Checks">
              <h2 class="font-medium">
                <button
                  type="button"
                  data-vim-item
                  class="flex w-full items-center gap-2 rounded-xl px-6 py-3 text-left transition-colors duration-fast hover:bg-muted/50 focus-visible:outline-2 focus-visible:outline-ring focus-visible:-outline-offset-2"
                  :aria-expanded="checksOpen"
                  @click="checksToggled = !checksOpen"
                >
                  <PRChecks :checks="checks" icon-only />{{ checksLabel(checks) }}
                  <ChevronRight class="ml-auto size-3.5 shrink-0 text-muted-foreground transition-transform duration-fast" :class="checksOpen && 'rotate-90'" aria-hidden="true" />
                </button>
              </h2>
              <Reveal axis="y" :open="checksOpen">
                <PRCheckList :checks="checks" :pr-url="overview.summary.html_url" class="mx-6 mb-3 border-t border-border" />
              </Reveal>
            </section>
          </Reveal>

          <div key="mode" class="flex items-center gap-2" :class="cascade && 'wow-rise'" :style="{ '--i': 1 }">
            <h2 class="text-sm font-semibold">Activity</h2>
            <SegmentedSwitch v-model="mode" :options="MODES" class="ml-auto" aria-label="Activity layout" />
          </div>

          <PRTimelinePanel v-if="mode === 'timeline'" key="timeline" :timeline="timeline" :threads="threads" :error="timelineError" class="animate-in fade-in-0 animation-duration-base" @retry="emit('retry-timeline')" />

          <template v-for="section in (mode === 'details' ? sectionOrder : [])" :key="section">
            <section v-if="section === 'general'">
              <div class="flex items-center justify-between" :class="cascade && 'wow-rise'" :style="{ '--i': cardIndex('general', 0) }">
                <h2 class="text-sm font-semibold">General comments</h2>
                <CountUp :value="visibleGeneralComments.length" class="text-xs text-muted-foreground" />
              </div>

              <!-- Margins on the items, not space-y: a card opening or closing takes its gap with it. -->
              <TransitionGroup tag="div" v-bind="cardCollapse" @before-enter="celebrateNew">
                <div v-if="visibleGeneralComments.length === 0" key="empty" class="mt-3" :class="collapsible">
                  <div class="min-h-0">
                    <EmptyNote>No general pull request comments.</EmptyNote>
                  </div>
                </div>

                <div v-for="(comment, index) in visibleGeneralComments" :key="comment.id" class="mt-3" :class="collapsible">
                  <div class="min-h-0">
                    <Card :class="[cardClass, cascade && cardIndex('general', index) < 15 && 'card-in']" :style="{ '--i': cardIndex('general', index) }">
                      <EditableComment kind="issue_comment" :id="comment.id" :target="comment" class="space-y-4 px-4">
                        <template #header>
                          <div class="flex flex-1 items-center gap-3 min-w-0">
                            <img
                              v-if="comment.author_avatar && avatarSrc(avatarKey('pr-comment', comment.id), comment.author_avatar)"
                              :src="avatarSrc(avatarKey('pr-comment', comment.id), comment.author_avatar)"
                              :alt="comment.author_login"
                              class="h-7 w-7 rounded-full bg-muted"
                              :class="cascade && 'wow-pop'"
                              @error="handleAvatarError(avatarKey('pr-comment', comment.id), comment.author_avatar)"
                            />
                            <span v-else :class="avatarFallbackClass">
                              {{ avatarInitial(comment.author_login) }}
                            </span>
                            <div class="min-w-0">
                              <div class="text-sm font-medium truncate">{{ comment.author_login }}</div>
                              <div class="text-xs text-muted-foreground">{{ formatDateTime(comment.created_at) }}</div>
                            </div>
                          </div>
                          <div v-if="cmds.length" :class="hoverRunClass">
                            <SplitRunButton :commands="cmds" kind="comment" :input="comment.body" @ran="emit('ran')" />
                          </div>
                        </template>
                        <div :class="surfaceClass">
                          <PlainMarkdownBody :content="comment.body" :baseURL="comment.html_url" :toggle-task="taskToggler(pr, 'issue_comment', comment.id, comment)" />
                        </div>
                      </EditableComment>
                    </Card>
                  </div>
                </div>
              </TransitionGroup>
            </section>

            <section v-else>
              <div class="flex items-center justify-between" :class="cascade && 'wow-rise'" :style="{ '--i': cardIndex('reviews', 0) }">
                <h2 class="text-sm font-semibold">
                  Reviews
                  <Transition v-bind="crossfade">
                    <span v-if="hasOpenReview" class="ml-1 font-normal text-xs text-muted-foreground">· open threads</span>
                  </Transition>
                </h2>
                <div class="flex items-center gap-3">
                  <SegmentedSwitch v-model="showResolvedReviews" :options="REVIEW_FILTERS" aria-label="Review filter" />
                  <!-- The pseudo-element reserves the widest count, so the switch beside it never moves under the pointer. -->
                  <span
                    class="grid justify-items-end text-xs text-muted-foreground tabular-nums after:invisible after:h-0 after:content-[attr(data-widest)] after:[grid-area:1/1]"
                    :data-widest="`${reviewTotal} of ${reviewTotal}`"
                  >
                    <span class="[grid-area:1/1]">
                      <CountUp :value="visibleReviews.length" /><template v-if="reviewTotal > visibleReviews.length"> of <CountUp :value="reviewTotal" /></template>
                    </span>
                  </span>
                </div>
              </div>

              <TransitionGroup tag="div" v-bind="cardCollapse" @before-enter="celebrateNew">
                <div v-if="visibleReviews.length === 0" key="empty" class="mt-3" :class="collapsible">
                  <div class="min-h-0">
                    <EmptyNote>No submitted reviews to show.</EmptyNote>
                  </div>
                </div>

                <div v-for="(review, index) in visibleReviews" :key="review.review_id" class="mt-3" :class="collapsible">
                  <div class="min-h-0">
                    <Card :class="[cardClass, cascade && cardIndex('reviews', index) < 15 && 'card-in']" :style="{ '--i': cardIndex('reviews', index) }">
                      <EditableComment kind="review" :id="review.review_id" :target="review" class="space-y-4 px-4">
                        <template #header>
                          <div class="flex flex-1 items-center gap-3 min-w-0">
                            <img
                              v-if="review.author_avatar && avatarSrc(avatarKey('review', review.review_id), review.author_avatar)"
                              :src="avatarSrc(avatarKey('review', review.review_id), review.author_avatar)"
                              :alt="review.author_login"
                              class="h-7 w-7 rounded-full bg-muted"
                              :class="cascade && 'wow-pop'"
                              @error="handleAvatarError(avatarKey('review', review.review_id), review.author_avatar)"
                            />
                            <span v-else :class="avatarFallbackClass">
                              {{ avatarInitial(review.author_login) }}
                            </span>
                            <div class="min-w-0">
                              <div class="flex items-center gap-2 min-w-0 flex-wrap">
                                <span class="text-sm font-medium truncate">{{ review.author_login }}</span>
                                <Badge variant="secondary" class="font-normal shrink-0" size="sm">{{ reviewLabel(review) }}</Badge>
                                <span data-burst class="relative inline-flex shrink-0 rounded-full" :class="cascade && 'pop-late'">
                                  <Badge variant="outline" size="sm"><GuideVerdictIcon :verdict="reviewState(review.state).verdict" class="size-3! *:size-3!" aria-hidden="true" /> {{ reviewState(review.state).label }}</Badge>
                                </span>
                              </div>
                              <div class="text-xs text-muted-foreground">{{ formatDateTime(review.submitted_at) }}</div>
                            </div>
                          </div>
                          <!-- The explicit duration lets the ring finish: left to itself the enter ends with the shorter pop. -->
                          <Transition
                            enter-active-class="wow-pop wow-ring"
                            leave-active-class="transition-[opacity,scale] duration-faster"
                            leave-to-class="opacity-0 scale-90"
                            :duration="{ enter: 700, leave: 80 }"
                          >
                            <span v-if="review.all_threads_resolved" class="relative inline-flex shrink-0 self-start rounded-full">
                              <Badge variant="secondary" size="sm"><DrawnCheck /> All threads resolved</Badge>
                            </span>
                          </Transition>
                          <div v-if="cmds.length" class="self-start" :class="hoverRunClass">
                            <SplitRunButton
                              :commands="cmds"
                              kind="review"
                              :input="reviewInput(review, threads)"
                              label="Run review"
                              @ran="emit('ran')"
                            />
                          </div>
                        </template>
                        <div class="space-y-3">
                          <div v-if="review.body" :class="surfaceClass">
                            <PlainMarkdownBody :content="review.body" :baseURL="review.html_url" :toggle-task="taskToggler(pr, 'review', review.review_id, review)" />
                          </div>
                          <div v-else class="text-sm text-muted-foreground">No review body.</div>

                          <div v-if="review.has_threads" class="text-xs text-muted-foreground">
                            <CountUp :value="review.resolved_thread_count" /> of {{ review.total_thread_count }} thread{{ review.total_thread_count !== 1 ? 's' : '' }} resolved
                          </div>
                        </div>
                      </EditableComment>
                    </Card>
                  </div>
                </div>
              </TransitionGroup>
            </section>
          </template>
        </TransitionGroup>
      </div>
    </Transition>
  </div>
</template>

<style scoped>
.card-in {
  transform-origin: 50% 0;
  animation: card-in var(--transition-duration-show) var(--ease-spring) backwards;
  animation-delay: calc(min(var(--i, 0), 14) * 70ms);
}
@keyframes card-in {
  from {
    opacity: 0;
    transform: perspective(60rem) translateY(2.5rem) rotateX(-32deg) scale(0.92);
  }
}
/* Lands after the card that carries it. */
.pop-late {
  animation: wow-pop var(--transition-duration-slower) var(--ease-spring) backwards;
  animation-delay: calc(min(var(--i, 0), 14) * 70ms + 300ms);
}
.labels > :nth-child(2) { --i: 1; }
.labels > :nth-child(3) { --i: 2; }
.labels > :nth-child(4) { --i: 3; }
.labels > :nth-child(n + 5) { --i: 4; }
/* The global reduced-motion rule shortens animations but keeps their delay, which would leave these hidden for it. */
@media (prefers-reduced-motion: reduce) {
  .card-in,
  .pop-late {
    animation: none;
  }
}
</style>
