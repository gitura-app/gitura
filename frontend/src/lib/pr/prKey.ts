/** A pull request's `owner/repo#number`, the key the list rows, review-view updates and ignore entries share. */
export function prKey(pr: { owner: string; repo: string; number: number }): string {
  return `${pr.owner}/${pr.repo}#${pr.number}`
}
