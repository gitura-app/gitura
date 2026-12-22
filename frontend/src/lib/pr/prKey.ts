import type { PRId } from '@/types/pr'

/** A pull request's `owner/repo#number`, the key the list rows, review-view updates and ignore entries share. */
export function prKey(pr: PRId): string {
  return `${pr.owner}/${pr.repo}#${pr.number}`
}

/** prKey in lower case, for maps: GitHub ignores the case of owners and repositories. */
export function prMapKey(pr: PRId): string {
  return prKey(pr).toLowerCase()
}

/** Whether a and b are one pull request; GitHub ignores the case of owners and repositories. */
export function samePR(a: PRId, b: PRId): boolean {
  return prMapKey(a) === prMapKey(b)
}
