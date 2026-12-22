import { describe, it, expect, vi, beforeEach } from 'vite-plus/test'
import { mount, flushPromises } from '@vue/test-utils'

const replyToComment = vi.fn()
vi.mock('@/api/pr', () => ({ ReplyToComment: (...a: unknown[]) => replyToComment(...a) }))

import ReplyComposer from './ReplyComposer.vue'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const pr = { owner: 'o', repo: 'r', number: 1 }
const mountOn = (threadRootId: number, target = pr) =>
  mount(ReplyComposer, { props: { threadRootId }, global: { provide: { [REVIEW_TARGET]: () => target } } })

const textarea = (w: ReturnType<typeof mount>) => w.find('textarea').element as HTMLTextAreaElement

describe('ReplyComposer', () => {
  beforeEach(() => replyToComment.mockReset())

  it('keeps an unsent reply per thread across unmount', async () => {
    const first = mountOn(41)
    await first.find('textarea').setValue('half-written')
    first.unmount()

    expect(textarea(mountOn(41)).value).toBe('half-written')
    expect(textarea(mountOn(42)).value).toBe('')
  })

  it('blocks a second send of the same thread from another composer', async () => {
    let resolve!: (c: object) => void
    replyToComment.mockReturnValue(new Promise((r) => (resolve = r)))
    const conversation = mountOn(7)
    const files = mountOn(7)

    await conversation.find('textarea').setValue('first')
    await conversation.find('button').trigger('click')
    await flushPromises()
    expect(textarea(files).disabled).toBe(true)
    await files.find('button').trigger('click')
    expect(replyToComment).toHaveBeenCalledTimes(1)

    resolve({ id: 1, in_reply_to_id: 7 })
    await flushPromises()
    expect(textarea(files).disabled).toBe(false)
    expect(textarea(files).value).toBe('')
  })

  it('replies on the PR of its own page, whatever other page opens while the reply is sent', async () => {
    const other = { owner: 'o', repo: 'r', number: 2 }
    let resolve!: (c: object) => void
    replyToComment.mockReturnValueOnce(new Promise((r) => (resolve = r))).mockResolvedValueOnce({ id: 3 })
    const first = mountOn(8)
    await first.find('textarea').setValue('on one')
    await first.find('button').trigger('click')
    first.unmount()

    const second = mountOn(9, other)
    await second.find('textarea').setValue('on two')
    await second.find('button').trigger('click')
    resolve({ id: 2 })
    await flushPromises()
    expect(replyToComment.mock.calls).toEqual([[pr, 8, 'on one'], [other, 9, 'on two']])
  })
})
