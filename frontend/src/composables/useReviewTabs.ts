import { reactive, ref } from 'vue'

export type ReviewTab = 'overview' | 'conversation' | 'files'

// Shared so the rail can switch the review tab that PRReviewPage owns.
const reviewTab = ref<ReviewTab>('overview')

/** Counts the rail shows on each tab button; 0 hides the badge. */
const tabBadges = reactive<Record<ReviewTab, number>>({ overview: 0, conversation: 0, files: 0 })

/** Replies agents proposed on the open PR that wait on the user; the rail marks Conversation with them. */
const proposalCount = ref(0)

/** How Overview lists activity; kept for the session, across PRs. */
const overviewMode = ref<'details' | 'timeline'>('details')

/** Shared review-tab state: the active tab, the per-tab badge counts, the proposed replies and the Overview mode. */
export function useReviewTabs() {
  return { reviewTab, tabBadges, proposalCount, overviewMode }
}
