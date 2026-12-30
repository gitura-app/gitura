import type { PRChecks } from '@/types/model'

/** Identifies a GitHub PR plus the header fields shown before the review loads. */
export interface PRRef {
  owner: string
  repo: string
  number: number
  title: string
  state?: string
  is_draft?: boolean
  html_url?: string
  checks?: PRChecks
  /** Its place in a GitHub stack, 1 at the bottom, and the branch the stack merges into; unset outside one. */
  stack?: { position: number; size: number; base: string }
}

/** What names a pull request in a backend call. */
export type PRId = Pick<PRRef, 'owner' | 'repo' | 'number'>

/** The local checkout at path, open for review in the session StartLocalReview returned. */
export interface LocalReview {
  local: number
  path: string
}

/** The review a backend call acts on. */
export type ReviewTarget = PRId | LocalReview
