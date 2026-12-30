import { describe, it, expect, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import PROverviewPanel from './PROverviewPanel.vue'
import type * as model from '@/types/model'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'

const global = { provide: { [REVIEW_TARGET]: () => ({ owner: 'o', repo: 'r', number: 1 }) } }

const setText = vi.hoisted(() => vi.fn(() => Promise.resolve()))
vi.mock('@wailsio/runtime', async (importOriginal) => ({ ...(await importOriginal<object>()), Clipboard: { SetText: setText } }))

function overview(review: Partial<model.ReviewDTO>): model.PROverviewDTO {
  const summary: model.PullRequestSummary = {
    id: 0, number: 0, title: '', state: '', is_draft: false, has_conflicts: false, body: '', head_branch: '', head_owner: '', head_repo: '', base_branch: '',
    head_sha: '', node_id: '', html_url: '', author_login: '', owner: '', repo: '', comment_count: 0, unresolved_count: 0, labels: [],
  }
  const base: model.ReviewDTO = {
    review_id: 1, author_login: 'a', state: 'COMMENTED', body: 'x', author_avatar: '', submitted_at: '', html_url: '',
    all_threads_resolved: false, has_threads: false, resolved_thread_count: 0, total_thread_count: 0,
  }
  return { summary, general_comments: [], reviews: [{ ...base, ...review }], review_numbers: {} }
}

function sectionHeadings(o: model.PROverviewDTO): string[] {
  return mount(PROverviewPanel, { props: { overview: o, timeline: null, threads: [] }, global }).findAll('section h2').map((h) => h.text().split('·')[0].trim())
}

describe('PROverviewPanel labels', () => {
  it('shows each label in its GitHub color with readable text', () => {
    const o = overview({})
    o.summary.labels = [
      { name: 'bug', color: 'd73a4a', description: 'Broken' },
      { name: 'docs', color: 'fef2c0', description: '' },
      { name: 'green', color: '00ff00', description: '' },
    ]
    const chips = mount(PROverviewPanel, { props: { overview: o, timeline: null, threads: [] }, global }).findAll('[aria-label="Labels"] li')
    expect(chips.map((c) => [c.text(), c.attributes('style')])).toEqual([
      ['bug', 'background-color: rgb(215, 58, 74); color: rgb(255, 255, 255);'],
      ['docs', 'background-color: rgb(254, 242, 192); color: rgb(31, 35, 40);'],
      ['green', 'background-color: rgb(0, 255, 0); color: rgb(31, 35, 40);'],
    ])
    expect(chips[0].attributes('title')).toBe('Broken')
  })
})

describe('PROverviewPanel branches', () => {
  it('shows base and head, marks a fork head with its owner, and copies the bare branch name', async () => {
    const o = overview({})
    Object.assign(o.summary, { owner: 'acme', base_branch: 'main', head_branch: 'fix/x', head_owner: 'someone' })
    const buttons = mount(PROverviewPanel, { props: { overview: o, timeline: null, threads: [] }, global }).findAll('[aria-label="Branches"] button')
    expect(buttons.map((b) => b.text())).toEqual(['main', 'someone:fix/x'])
    expect(buttons[1].attributes('aria-label')).toBe('Copy head branch someone:fix/x')

    await buttons[0].trigger('click')
    await buttons[1].trigger('click')
    // The runtime loads on first use, which takes longer than a microtask under vitest.
    await vi.waitFor(() => expect(setText.mock.calls).toEqual([['main'], ['fix/x']]))
  })

  it('omits the owner when the head is in the same repository, whatever casing the PR was opened with', () => {
    const o = overview({})
    Object.assign(o.summary, { owner: 'ACME', base_branch: 'main', head_branch: 'fix/x', head_owner: 'acme' })
    expect(mount(PROverviewPanel, { props: { overview: o, timeline: null, threads: [] }, global }).findAll('[aria-label="Branches"] button')[1].text()).toBe('fix/x')
  })
})

describe('PROverviewPanel review placement', () => {
  it('puts reviews above general comments while a review has unresolved conversations', () => {
    expect(sectionHeadings(overview({ has_threads: true, all_threads_resolved: false }))).toEqual(['Reviews', 'General comments'])
  })

  it('puts reviews last once every review is resolved or has no conversations', () => {
    expect(sectionHeadings(overview({ has_threads: true, all_threads_resolved: true }))).toEqual(['General comments', 'Reviews'])
    expect(sectionHeadings(overview({ has_threads: false, all_threads_resolved: false }))).toEqual(['General comments', 'Reviews'])
  })
})

describe('PROverviewPanel activity layout', () => {
  it('swaps the detail sections for the timeline and reports the choice', async () => {
    const wrapper = mount(PROverviewPanel, { props: { overview: overview({}), timeline: null, threads: [] }, global })
    await wrapper.get('button[aria-pressed="false"]').trigger('click')
    expect(wrapper.emitted('update:mode')).toEqual([['timeline']])

    await wrapper.setProps({ mode: 'timeline' })
    expect(wrapper.findAll('section')).toHaveLength(0)
    expect(wrapper.text()).toContain('Loading timeline')
  })
})

describe('PROverviewPanel load failures', () => {
  const retry = async (props: { overview: model.PROverviewDTO | null; error?: string; timelineError?: string; mode?: 'timeline' }) => {
    const wrapper = mount(PROverviewPanel, { props: { timeline: null, threads: [], ...props }, global })
    const alert = wrapper.get('[role="alert"]')
    await alert.get('button').trigger('click')
    return { text: alert.text(), emitted: wrapper.emitted() }
  }

  it('says why the overview is missing and offers Retry', async () => {
    const { text, emitted } = await retry({ overview: null, error: 'GitHub: 502' })
    expect(text).toContain('Could not load the overview')
    expect(text).toContain('GitHub: 502')
    expect(emitted.retry).toHaveLength(1)
  })

  it('says why the timeline is missing and offers Retry', async () => {
    const { text, emitted } = await retry({ overview: overview({}), timelineError: 'GitHub: 502', mode: 'timeline' })
    expect(text).toContain('Could not load the timeline')
    expect(text).toContain('GitHub: 502')
    expect(emitted['retry-timeline']).toHaveLength(1)
  })

  it('shows that the overview is loading while there is no error', () => {
    expect(mount(PROverviewPanel, { props: { overview: null, timeline: null, threads: [] }, global }).get('[role="status"]').text()).toBe('Loading overview…')
  })
})

describe('PROverviewPanel review numbers', () => {
  it('labels reviews with the PR-wide number, not their position in the filtered list', () => {
    const o = overview({ review_id: 22 })
    o.review_numbers = { 11: 1, 22: 2 }
    expect(mount(PROverviewPanel, { props: { overview: o, timeline: null, threads: [] }, global }).text()).toContain('Review 2')
  })
})

describe('PROverviewPanel checks', () => {
  const checks = (c: Partial<model.PRChecks>): model.PRChecks => ({ state: 'failure', total: 5, passed: 3, failed: 2, pending: 0, skipped: 0, failures: [], ...c })
  const panel = (c?: model.PRChecks) => mount(PROverviewPanel, { props: { overview: overview({}), timeline: null, threads: [], checks: c }, global })

  const runs = [
    { name: 'docs', result: 'skipped', state: 'skipped', url: '' },
    { name: 'build', result: 'passed', state: 'success', url: '' },
    { name: 'slow', result: 'pending', state: 'in_progress', url: '' },
    { name: 'e2e', result: 'failed', state: 'timed_out', url: 'https://ci/1' },
  ]

  it('lists every check with links, failed ones first, and where to find the rest', () => {
    const section = panel(checks({ failed: 3, runs })).get('[aria-label="Checks"]')
    expect(section.get('h2').text()).toBe('3 of 5 checks failed')
    expect(section.get('h2 span').attributes('title')).toBeUndefined()
    expect(section.findAll('li').map((l) => l.text())).toEqual(['e2etimed out', 'slowin progress', 'buildpassed', 'docsskipped', '1 more on GitHub'])
    expect(section.get('a').attributes('href')).toBe('https://ci/1')
  })

  it('opens by itself only when a check failed, until toggled', async () => {
    const wrapper = panel(checks({ state: 'success', failed: 0, runs }))
    const toggle = wrapper.get('[aria-label="Checks"] button')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await wrapper.setProps({ checks: checks({ runs }) })
    expect(toggle.attributes('aria-expanded')).toBe('true')
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('false')
  })

  it('stays closed for a pull request without checks', () => {
    expect(panel(checks({ state: 'none', total: 0 })).get('[aria-label="Checks"]').element.closest('[inert]')).not.toBeNull()
    expect(panel().find('[aria-label="Checks"]').exists()).toBe(false)
  })
})
