import { describe, it, expect, vi } from 'vite-plus/test'
import { mount, flushPromises } from '@vue/test-utils'
import { reactive } from 'vue'
import type { UnsentComments } from '@/lib/diff/diffLayout'
import DiffFileView from './DiffFileView.vue'
import { fileKey } from '@/lib/diff/fileTree'
import type * as model from '@/types/model'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const global = { provide: { [REVIEW_TARGET]: () => ({ owner: 'o', repo: 'r', number: 1 }) } }
const ctx = (n: number) => ({ type: 'context', old_no: n, new_no: n, content: `line ${n}` })
const file = { filename: 'a.ts', status: 'modified', additions: 0, deletions: 0, changes: 0, is_binary: false } as model.PRFileDTO
const diff = {
  filename: 'a.ts',
  status: 'modified',
  is_binary: false,
  total_additions: 0,
  total_deletions: 0,
  hunks: [{ header: '@@', old_start: 1, old_lines: 3, new_start: 1, new_lines: 3, lines: [ctx(1), ctx(2), ctx(3)] }],
} as model.ParsedDiffDTO

describe('DiffFileView', () => {
  it('collapses unplaced comments together without losing an unsent reply', async () => {
    const thread = {
      root_id: 1, line: 99, side: 'RIGHT', resolved: false, outdated: false,
      comments: [{ id: 1, body: 'outside', author_login: 'dev' }],
    } as model.CommentThreadDTO
    const draft = { path: 'a.ts', line: 100, side: 'RIGHT', body: 'pending' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [thread], drafts: [draft], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      global,
    })
    const toggle = wrapper.findAll('button[aria-expanded]').find((b) => b.text().includes('outside the visible diff'))
    expect(toggle).toBeDefined()
    if (!toggle) throw new Error('Missing unplaced comments toggle')
    expect(toggle.text()).toBe('2 comments outside the visible diff · 1 pending')
    await wrapper.find('textarea').setValue('unfinished reply')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('textarea').element.closest('[inert]')).not.toBeNull()
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('unfinished reply')
    expect(wrapper.find('textarea').element.closest('[inert]')).toBeNull()
    wrapper.unmount()
  })

  it('shows a reply draft in its thread, and one whose thread is not shown on the file', () => {
    const thread = {
      root_id: 1, node_id: 'T1', line: 2, side: 'RIGHT', resolved: true, outdated: false,
      comments: [{ id: 1, body: 'root', author_login: 'dev' }],
    } as model.CommentThreadDTO
    const reply = { path: 'a.ts', line: 0, side: 'RIGHT', body: 'my reply', thread_id: 'T1' } as model.DraftCommentDTO
    const orphan = { path: 'a.ts', line: 0, side: 'RIGHT', body: 'lost reply', thread_id: 'T9' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [thread], drafts: [reply, orphan], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      global,
    })
    expect(wrapper.text()).not.toContain('outside the visible diff')
    const cards = wrapper.findAll('.border-dashed')
    expect(cards.map((c) => c.text().includes('lost reply'))).toContain(true)
    expect(cards.find((c) => c.text().includes('lost reply'))?.text()).toContain('Reply · submitted with your review')
    const inThread = wrapper.findAll('.font-sans').find((el) => el.text().includes('root'))
    expect(inThread?.text()).toContain('Reply · submitted with your review')
    expect(inThread?.text()).toContain('my reply')
    wrapper.unmount()
  })

  it('shows a reply on the file when the diff has no hunks to hold its thread', () => {
    const thread = {
      root_id: 1, node_id: 'T1', line: 2, side: 'RIGHT', resolved: false, outdated: true,
      comments: [{ id: 1, body: 'root', author_login: 'dev' }],
    } as model.CommentThreadDTO
    const reply = { path: 'a.ts', line: 0, side: 'RIGHT', body: 'my reply', thread_id: 'T1' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file: { ...file, is_binary: true }, diff: null, threads: [thread], drafts: [reply], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      global,
    })
    expect(wrapper.text()).toContain('my reply')
    wrapper.unmount()
  })

  it('starts collapsed when every unplaced comment is resolved', async () => {
    const thread = {
      root_id: 1, line: 99, side: 'RIGHT', resolved: true, outdated: true,
      comments: [{ id: 1, body: 'outside', author_login: 'dev' }],
    } as model.CommentThreadDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [thread], drafts: [], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      global,
    })
    expect(wrapper.find('button[aria-expanded]').attributes('aria-expanded')).toBe('false')
    await wrapper.setProps({ threads: [{ ...thread, resolved: false }] })
    expect(wrapper.find('button[aria-expanded]').attributes('aria-expanded')).toBe('true')
    wrapper.unmount()
  })

  it('opens the strip and counts a reply to a thread outside the diff, then keeps a manual collapse', async () => {
    const thread = {
      root_id: 1, node_id: 'T1', line: 99, side: 'RIGHT', resolved: true, outdated: true,
      comments: [{ id: 1, body: 'outside', author_login: 'dev' }],
    } as model.CommentThreadDTO
    const reply = { id: 7, path: 'a.ts', line: 0, side: 'RIGHT', body: 'my reply', thread_id: 'T1' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [thread], drafts: [], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      global,
    })
    const toggle = () => wrapper.find('button[aria-expanded]')
    expect(toggle().attributes('aria-expanded')).toBe('false')
    await wrapper.setProps({ drafts: [reply] })
    expect(toggle().attributes('aria-expanded')).toBe('true')
    expect(toggle().text()).toBe('1 comment outside the visible diff · 1 pending')
    await toggle().trigger('click')
    await wrapper.setProps({ drafts: [{ ...reply, body: 'my reply, edited' }] })
    expect(toggle().attributes('aria-expanded')).toBe('false')
    wrapper.unmount()
  })

  it('offers the strip toggle when only pending comments are outside the diff', () => {
    const draft = { path: 'a.ts', line: 100, side: 'RIGHT', body: 'pending' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff, threads: [], drafts: [draft], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
    })
    expect(wrapper.find('button[aria-expanded]').text()).toBe('1 comment outside the visible diff · 1 pending')
    wrapper.unmount()
  })

  it('keeps the comment target fixed while a post is in flight', async () => {
    let resolve!: (ok: boolean) => void
    const postComment = vi.fn(() => new Promise<boolean>((r) => (resolve = r)))
    const wrapper = mount(DiffFileView, {
      props: { file, diff, commentable: true, threads: [], drafts: [], showThreads: true,
      wrapLines: true, postComment, unsentComments: reactive(new Map()) as UnsentComments },
      attachTo: document.body,
    })
    const press = async (n: number) => {
      await wrapper.find(`button[aria-label="Comment on new line ${n}"]`).trigger('mousedown', { button: 0 })
      window.dispatchEvent(new MouseEvent('mouseup'))
      await flushPromises()
    }

    await press(1)
    await wrapper.find('textarea').setValue('feedback')
    await wrapper.find('[aria-label="Add as single comment"]').trigger('click')
    await press(3)

    expect(postComment).toHaveBeenCalledWith(expect.objectContaining({ line: 1, side: 'RIGHT' }), 'immediate')
    resolve(false)
    await flushPromises()
    const selected = wrapper.findAll('button[aria-label^="Comment on new line"]').filter((b) =>
      b.element.parentElement?.className.includes('bg-primary/15'),
    )
    expect(selected.map((b) => b.text())).toEqual(['1'])
    wrapper.unmount()
  })

  it('extends a comment range in its hunk after an earlier hunk is dropped', async () => {
    const hunk = (start: number) => ({ header: '@@', old_start: start, old_lines: 3, new_start: start, new_lines: 3, lines: [ctx(start), ctx(start + 1), ctx(start + 2)] })
    const two = { ...diff, hunks: [hunk(1), hunk(10)] } as model.ParsedDiffDTO
    const wrapper = mount(DiffFileView, {
      props: { file, diff: two, commentable: true, threads: [], drafts: [], showThreads: true,
        wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      attachTo: document.body,
    })
    const press = async (n: number, shiftKey = false) => {
      await wrapper.find(`button[aria-label="Comment on new line ${n}"]`).trigger('mousedown', { button: 0, shiftKey })
      window.dispatchEvent(new MouseEvent('mouseup'))
      await flushPromises()
    }

    await press(11)
    await wrapper.setProps({ diff: { ...diff, hunks: [hunk(10)] } as model.ParsedDiffDTO })
    await press(12, true)

    const selected = wrapper.findAll('button[aria-label^="Comment on new line"]').filter((b) =>
      b.element.parentElement?.className.includes('bg-primary/15'),
    )
    expect(selected.map((b) => b.text())).toEqual(['11', '12'])
    wrapper.unmount()
  })

  it('extends a restored comment range in its hunk after an earlier hunk is dropped', async () => {
    const hunk = (start: number) => ({ header: '@@', old_start: start, old_lines: 3, new_start: start, new_lines: 3, lines: [ctx(start), ctx(start + 1), ctx(start + 2)] })
    const props = { file, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true,
      postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments }
    const first = mount(DiffFileView, { props: { ...props, diff: { ...diff, hunks: [hunk(1), hunk(10)] } as model.ParsedDiffDTO }, attachTo: document.body })
    await first.find('button[aria-label="Comment on new line 11"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await first.find('textarea').setValue('half a thought')
    first.unmount()

    const second = mount(DiffFileView, { props: { ...props, diff: { ...diff, hunks: [hunk(10)] } as model.ParsedDiffDTO }, attachTo: document.body })
    await second.find('button[aria-label="Comment on new line 12"]').trigger('mousedown', { button: 0, shiftKey: true })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()

    const selected = second.findAll('button[aria-label^="Comment on new line"]').filter((b) =>
      b.element.parentElement?.className.includes('bg-primary/15'),
    )
    expect(selected.map((b) => b.text())).toEqual(['11', '12'])
    second.unmount()
  })

  it('sends a comment with the head, submodule range and file its form was opened on, and keeps the text when that send fails', async () => {
    const postComment = vi.fn(() => Promise.resolve(false))
    const unsentComments: UnsentComments = reactive(new Map())
    const inner = { ...file, filename: 'lib/a.ts', repo: 'lib', submodule: 'lib' } as model.PRFileDTO
    const wrapper = mount(DiffFileView, {
      props: { file: inner, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment, unsentComments, headSha: 'old', submoduleRange: 'a..b' },
      attachTo: document.body,
    })
    await wrapper.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await wrapper.find('textarea').setValue('on old code')
    await wrapper.setProps({ headSha: 'new', submoduleRange: 'a..c' })
    await wrapper.find('[aria-label="Add to review"]').trigger('click')
    await flushPromises()

    expect(postComment).toHaveBeenCalledWith(expect.objectContaining({ path: 'lib/a.ts', submodule: 'lib', head_sha: 'old', range: 'a..b', line: 2 }), 'draft')
    expect((wrapper.find('textarea').element as HTMLTextAreaElement).value).toBe('on old code')
    wrapper.unmount()
    expect(unsentComments.get(fileKey(inner))?.target.headSha).toBe('old')
  })

  it('closes the form as soon as a comment on a submodule file is posted now, with no inline thread to wait for', async () => {
    const postComment = vi.fn(() => Promise.resolve(true))
    const inner = { ...file, filename: 'lib/a.ts', repo: 'lib', submodule: 'lib' } as model.PRFileDTO
    const wrapper = mount(DiffFileView, {
      props: { file: inner, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true,
        postComment, unsentComments: reactive(new Map()) as UnsentComments, submoduleRange: 'a..b' },
      attachTo: document.body,
    })
    await wrapper.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await wrapper.find('textarea').setValue('now')
    await wrapper.find('[aria-label="Add as single comment"]').trigger('click')
    await flushPromises()

    expect(postComment).toHaveBeenCalledWith(expect.objectContaining({ path: 'lib/a.ts' }), 'immediate')
    expect(wrapper.find('textarea').exists()).toBe(false)
    wrapper.unmount()
  })

  it('lists a draft pinned to another submodule range with the unplaced ones instead of at its line', async () => {
    const inner = { ...file, filename: 'lib/a.ts', repo: 'lib', submodule: 'lib' } as model.PRFileDTO
    const draft = { path: 'lib/a.ts', submodule: 'lib', range: 'a..b', line: 2, side: 'RIGHT', body: 'pinned' } as model.DraftCommentDTO
    const wrapper = mount(DiffFileView, {
      props: { file: inner, diff, commentable: true, threads: [], drafts: [draft], showThreads: true, wrapLines: true,
        postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments, submoduleRange: 'a..b' },
    })
    expect(wrapper.text()).toContain('pinned')
    expect(wrapper.text()).not.toContain('Pending comments')

    await wrapper.setProps({ submoduleRange: 'a..c' })
    expect(wrapper.text()).toContain('Pending comments written on an earlier change of this submodule')
    expect(wrapper.text()).toContain('pinned')
  })

  it('keeps a half-written comment when the view is left and comes back', async () => {
    const unsentComments: UnsentComments = reactive(new Map())
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment: vi.fn(), unsentComments }
    const first = mount(DiffFileView, { props, attachTo: document.body })
    await first.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await first.find('textarea').setValue('half a thought')
    first.unmount()

    const second = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    expect((second.find('textarea').element as HTMLTextAreaElement).value).toBe('half a thought')
    second.unmount()
  })

  it('does not restore a comment that was still sending when the view was left', async () => {
    let resolve!: (ok: boolean) => void
    const unsentComments: UnsentComments = reactive(new Map())
    const postComment = vi.fn(() => new Promise<boolean>((r) => (resolve = r)))
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment, unsentComments }
    const first = mount(DiffFileView, { props, attachTo: document.body })
    await first.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await first.find('textarea').setValue('sent once')
    await first.find('[aria-label="Add as single comment"]').trigger('click')
    first.unmount()
    resolve(true)
    await flushPromises()

    expect(unsentComments.size).toBe(0)
    const second = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    expect(second.find('textarea').exists()).toBe(false)
    second.unmount()
  })

  it('brings a comment back when it fails to send after the view was left', async () => {
    let resolve!: (ok: boolean) => void
    const unsentComments: UnsentComments = reactive(new Map())
    const postComment = vi.fn(() => new Promise<boolean>((r) => (resolve = r)))
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment, unsentComments }
    const first = mount(DiffFileView, { props, attachTo: document.body })
    await first.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await first.find('textarea').setValue('try again')
    await first.find('[aria-label="Add as single comment"]').trigger('click')
    first.unmount()
    resolve(false)
    await flushPromises()

    const second = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    expect((second.find('textarea').element as HTMLTextAreaElement).value).toBe('try again')
    second.unmount()
  })

  it('keeps a failed comment when the file was reopened before the send failed', async () => {
    let resolve!: (ok: boolean) => void
    const unsentComments: UnsentComments = reactive(new Map())
    const postComment = vi.fn(() => new Promise<boolean>((r) => (resolve = r)))
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment, unsentComments }
    const first = mount(DiffFileView, { props, attachTo: document.body })
    await first.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    await first.find('textarea').setValue('retry me')
    await first.find('[aria-label="Add as single comment"]').trigger('click')
    first.unmount()
    const second = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    const locked = second.find('textarea').element as HTMLTextAreaElement
    expect(locked.value).toBe('retry me')
    expect(locked.disabled).toBe(true)
    resolve(false)
    await flushPromises()
    expect(locked.disabled).toBe(false)
    second.unmount()

    const third = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    expect((third.find('textarea').element as HTMLTextAreaElement).value).toBe('retry me')
    third.unmount()
  })

  it('locks a restored comment that is sending in every view of the file', async () => {
    let resolve!: (ok: boolean) => void
    const unsentComments: UnsentComments = reactive(new Map())
    unsentComments.set(file.filename, { target: { side: 'RIGHT', hunk: 0, line: 2 }, body: 'saved earlier' })
    const postComment = vi.fn(() => new Promise<boolean>((r) => (resolve = r)))
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment, unsentComments }
    const first = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    await first.find('[aria-label="Add as single comment"]').trigger('click')
    first.unmount()

    const second = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    expect(second.find('[aria-label="Add as single comment"]').attributes('disabled')).toBeDefined()
    expect(second.find('[aria-label="Add inline comment"]').attributes('aria-busy')).toBe('true')
    expect(second.text()).toContain('Sending…')
    await second.find('[aria-label="Add as single comment"]').trigger('click')
    expect(postComment).toHaveBeenCalledTimes(1)
    await second.find('button[aria-label="Comment on new line 3"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    expect((second.find('textarea').element as HTMLTextAreaElement).value).toBe('saved earlier')

    resolve(true)
    await flushPromises()
    expect(unsentComments.size).toBe(0)
    expect(second.find('textarea').exists()).toBe(false)
    second.unmount()
  })

  it('animates in only the inline rows added after the file is shown', async () => {
    const unsentComments: UnsentComments = reactive(new Map())
    unsentComments.set(file.filename, { target: { side: 'RIGHT', hunk: 0, line: 2 }, body: 'saved earlier' })
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment: vi.fn(), unsentComments }
    const wrapper = mount(DiffFileView, { props, attachTo: document.body })
    await flushPromises()
    const formRow = () => wrapper.findAll('transition-stub').find((t) => t.find('textarea').exists())
    expect(formRow()?.attributes('appear')).toBe('false')

    await wrapper.find('button[aria-label="Comment on new line 3"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    expect(formRow()?.attributes('appear')).toBe('true')
    wrapper.unmount()
  })

  it('does not re-render the diff while typing a comment', async () => {
    let paneUpdates = 0
    const props = { file, diff, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments }
    const wrapper = mount(DiffFileView, {
      props,
      attachTo: document.body,
      global: { mixins: [{ updated(this: { $options: { __name?: string } }) { if (this.$options.__name === 'DiffPane') paneUpdates++ } }] },
    })
    await wrapper.find('button[aria-label="Comment on new line 2"]').trigger('mousedown', { button: 0 })
    window.dispatchEvent(new MouseEvent('mouseup'))
    await flushPromises()
    paneUpdates = 0

    await wrapper.find('textarea').setValue('a')
    await wrapper.find('textarea').setValue('ab')

    expect(paneUpdates).toBe(0)
    wrapper.unmount()
  })

  describe('split scrolling', () => {
    // jsdom lays nothing out: each pane gets a scroll range by hand.
    async function panes(base: number, head: number, shown = diff) {
      const wrapper = mount(DiffFileView, {
        props: { file, diff: shown, commentable: true, threads: [], drafts: [], showThreads: true, wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
        attachTo: document.body,
      })
      // A new layout gets measured, which sets up the points the panes sync through.
      await wrapper.setProps({ diff: { ...shown, hunks: [...shown.hunks] } as model.ParsedDiffDTO })
      await flushPromises()
      const [left, right] = wrapper.findAll('.\\@container').map((w) => w.element)
      if (!left || !right) throw new Error('no split panes')
      for (const [el, height] of [[left, base], [right, head]] as const) {
        Object.defineProperty(el, 'clientHeight', { value: 400 })
        Object.defineProperty(el, 'scrollHeight', { value: height })
        Object.defineProperty(el, 'scrollTop', { value: 0, writable: true })
      }
      return { wrapper, left, right }
    }

    it('wheels the head when the base under the pointer has nowhere to go', async () => {
      const { wrapper, left, right } = await panes(400, 2000)
      left.dispatchEvent(new WheelEvent('wheel', { deltaY: 120 }))
      expect(right.scrollTop).toBe(120)
      wrapper.unmount()
    })

    it('jumps through changes in the base when the head fits, and to the last one on request', async () => {
      // Old lines 1-20 kept, 21 deleted, 22-40 kept, 41 deleted: the base's rows 20 and 40.
      const kept = (from: number, to: number, shift: number) =>
        Array.from({ length: to - from + 1 }, (_, i) => ({ type: 'context', old_no: from + i, new_no: from + i - shift, content: `line ${from + i}` }))
      const gone = (n: number) => ({ type: 'delete', old_no: n, new_no: 0, content: `gone ${n}` })
      const lines = [...kept(1, 20, 0), gone(21), ...kept(22, 40, 1), gone(41)]
      const deletions = { ...diff, hunks: [{ header: '@@', old_start: 1, old_lines: 41, new_start: 1, new_lines: 39, lines }] } as model.ParsedDiffDTO
      const { wrapper, left } = await panes(2000, 400, deletions)
      const rows = left.firstElementChild?.children ?? []
      Array.from(rows).forEach((row, i) => Object.defineProperty(row, 'offsetTop', { value: i * 20 }))

      // A quarter of the 400px pane above each change.
      expect(wrapper.vm.jumpChange(1)).toBe(true)
      expect(left.scrollTop).toBe(300)
      expect(wrapper.vm.jumpChange(1)).toBe(true)
      expect(left.scrollTop).toBe(700)
      expect(wrapper.vm.jumpChange(1)).toBe(false)
      left.scrollTop = 0
      expect(wrapper.vm.jumpChange(1, true)).toBe(true)
      expect(left.scrollTop).toBe(700)
      wrapper.unmount()
    })

    it('follows the base to its end when keys scrolled it from outside', async () => {
      const { wrapper, left, right } = await panes(1000, 2000)
      left.scrollTop = 600
      left.dispatchEvent(new Event('scroll'))
      expect(right.scrollTop).toBe(1600)
      wrapper.unmount()
    })
  })

  it('shows the binary state when only the loaded diff knows the file is binary', () => {
    const wrapper = mount(DiffFileView, {
      props: { file, diff: { ...diff, is_binary: true, hunks: [] }, commentable: true, threads: [], drafts: [], showThreads: true,
        wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
    })
    expect(wrapper.text()).toContain('Binary file')
    expect(wrapper.text()).not.toContain('No textual changes')
  })

  it('shows the review notices and the rename in one strip, and none when neither applies', () => {
    const props = { diff, commentable: true, threads: [], drafts: [], showThreads: true,
      wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments }
    const moved = { ...file, status: 'renamed', previous_filename: 'old/a.ts' } as model.PRFileDTO
    const both = mount(DiffFileView, { props: { ...props, file: moved }, slots: { notices: '<p>diverged</p>' } })
    const strip = both.find('p').element.parentElement
    expect(strip?.textContent).toContain('diverged')
    expect(strip?.textContent).toContain('Moved from old/a.ts')
    both.unmount()

    const plain = mount(DiffFileView, { props: { ...props, file } })
    expect(plain.find('.border-b.bg-muted\\/40').exists()).toBe(false)
    plain.unmount()
  })

  it('opens the comment form for the whole file from outside', async () => {
    const wrapper = mount(DiffFileView, {
      props: { file, diff, commentable: true, threads: [], drafts: [], showThreads: true,
        wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
    })
    wrapper.vm.commentOnFile()
    await flushPromises()
    expect(wrapper.text()).toContain('On this file')
    expect(wrapper.find('textarea').exists()).toBe(true)
    wrapper.unmount()
  })

  it('focuses the head pane so keys scroll the diff', () => {
    const wrapper = mount(DiffFileView, {
      props: { file, diff, commentable: true, threads: [], drafts: [], showThreads: true,
        wrapLines: true, postComment: vi.fn(), unsentComments: reactive(new Map()) as UnsentComments },
      attachTo: document.body,
    })
    wrapper.vm.focus()
    expect(document.activeElement).toBe(wrapper.find('[data-vim-scroll]').element)
    wrapper.unmount()
  })
})
