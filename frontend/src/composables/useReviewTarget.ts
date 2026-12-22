import { inject, provide, toValue, type InjectionKey } from 'vue'
import type { PRId, ReviewTarget } from '@/types/pr'

/** Where the page showing a review keeps its target; exported so a spec can mount a component without its page. */
export const REVIEW_TARGET: InjectionKey<() => ReviewTarget> = Symbol('reviewTarget')

/**
 * Names the review everything under the calling page acts on. A page shows one pull request or checkout for its whole
 * life; only a checkout's session changes, when the page starts it again, so that is given as a getter.
 */
export function provideReviewTarget(target: ReviewTarget | (() => ReviewTarget)): void {
  provide(REVIEW_TARGET, () => toValue(target))
}

/**
 * The review the page around this component shows, to read when an action starts and keep until it ends. Throws outside
 * such a page, as a guess could act on the wrong PR.
 */
export function useReviewTarget(): () => ReviewTarget {
  const target = inject(REVIEW_TARGET, null)
  if (!target) throw new Error('No review target: the page must call provideReviewTarget')
  return target
}

/** The pull request the page around this component shows; throws on a local checkout too. */
export function useReviewPR(): PRId {
  return requirePR(useReviewTarget()())
}

/** Narrows target to a pull request, for a call a local checkout has no counterpart of. */
export function requirePR(target: ReviewTarget): PRId {
  if ('local' in target) throw new Error('This needs a pull request, not a local checkout')
  return target
}
