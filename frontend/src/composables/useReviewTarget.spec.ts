import { describe, expect, it, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import type { ReviewTarget } from '@/types/pr'
import { provideReviewTarget, useReviewPR, useReviewTarget } from './useReviewTarget'

const pr = { owner: 'o', repo: 'r', number: 1 }

/** What use returns in a component under a page showing target, or under no page. */
function under<T>(use: () => T, target?: ReviewTarget | (() => ReviewTarget)): T | undefined {
  let got: T | undefined
  const Child = defineComponent(() => {
    got = use()
    return () => null
  })
  const Page = defineComponent(() => {
    if (target) provideReviewTarget(target)
    return () => h(Child)
  })
  mount(Page, { global: { config: { warnHandler: vi.fn() } } })
  return got
}

describe('useReviewTarget', () => {
  it('gives each page its own target', () => {
    expect(under(useReviewTarget, pr)?.()).toEqual(pr)
    expect(under(useReviewTarget, { ...pr, number: 2 })?.()).toEqual({ ...pr, number: 2 })
  })

  it('follows the session of a checkout started again, leaving a target already read as it was', () => {
    const session = ref(1)
    const target = under(useReviewTarget, () => ({ local: session.value, path: '/repo' }))
    const at = target?.()
    session.value = 2
    expect(at).toEqual({ local: 1, path: '/repo' })
    expect(target?.()).toEqual({ local: 2, path: '/repo' })
  })

  it('throws outside a review page', () => {
    expect(() => under(useReviewTarget)).toThrow('No review target')
  })
})

describe('useReviewPR', () => {
  it('gives the PR, and throws on a local checkout', () => {
    expect(under(useReviewPR, pr)).toEqual(pr)
    expect(() => under(useReviewPR, { local: 1, path: '/repo' })).toThrow('needs a pull request')
  })
})
