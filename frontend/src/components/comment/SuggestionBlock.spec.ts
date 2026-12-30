import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'
import type * as model from '@/types/model'
import SuggestionBlock from './SuggestionBlock.vue'

const commit = vi.hoisted(() => vi.fn())
vi.mock('@/api/pr', () => ({ CommitSuggestion: commit }))

const pr = { owner: 'o', repo: 'r', number: 1 }
const body = (code: string) => `\`\`\`suggestion\n${code}\n\`\`\``
const comment = (code: string): model.ReviewCommentDTO => ({
  id: 5, in_reply_to_id: 0, review_id: 1, body: body(code), author_login: 'dev', author_avatar: '', diff_hunk: '', created_at: '', is_suggestion: true,
})
const open = () => mount(SuggestionBlock, { props: { comment: comment('old()') }, global: { provide: { [REVIEW_TARGET]: () => pr } } })

describe('SuggestionBlock', () => {
  beforeEach(() => commit.mockReset())

  it('shows an edited suggestion as it reads now, and commits what is shown', async () => {
    commit.mockResolvedValue({ commit_sha: 'abcdef0', html_url: '' })
    const w = open()
    await w.setProps({ comment: comment('edited()') })
    expect(w.get('pre').text()).toBe('+edited()')
    await w.get('[aria-label="Accept suggestion and commit"]').trigger('click')
    await w.get('[aria-label="Confirm and commit suggestion"]').trigger('click')
    expect(commit).toHaveBeenCalledWith(pr, 5, body('edited()'), 'Apply suggestion from review')
  })

  it('sends what the user chose when an edit arrives while they type, and the new version only after saying so', async () => {
    commit.mockRejectedValueOnce(new Error('conflict: the suggestion changed')).mockResolvedValueOnce({ commit_sha: 'abcdef0', html_url: '' })
    const w = open()
    await w.get('[aria-label="Accept suggestion and commit"]').trigger('click')
    await w.setProps({ comment: comment('edited()') })
    await w.get('[aria-label="Confirm and commit suggestion"]').trigger('click')
    await flushPromises()
    expect(commit).toHaveBeenLastCalledWith(pr, 5, body('old()'), 'Apply suggestion from review')
    expect(w.get('[role="alert"]').text()).toBe('This suggestion was edited. Check the new version above, then commit it.')

    await w.get('[aria-label="Confirm and commit suggestion"]').trigger('click')
    expect(commit).toHaveBeenLastCalledWith(pr, 5, body('edited()'), 'Apply suggestion from review')
  })

  it.each([
    ['github:conflict — the file has changed', 'Conflict: the file has changed since this suggestion was made. Review the latest version.'],
    ['validation: not a suggestion', 'not a suggestion'],
  ])('says why a commit failed: %s', async (raw, shown) => {
    commit.mockRejectedValueOnce(new Error(raw))
    const w = open()
    await w.get('[aria-label="Accept suggestion and commit"]').trigger('click')
    await w.get('[aria-label="Confirm and commit suggestion"]').trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toBe(shown)
  })
})
