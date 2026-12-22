import { describe, it, expect, afterEach } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import SideRail from './SideRail.vue'
import { useReviewTabs } from '@/composables/useReviewTabs'

const { tabBadges, proposalCount } = useReviewTabs()

const meta = { owner: 'acme', repo: 'web', number: 1, title: 'Fix it' }

describe('SideRail view badges', () => {
  afterEach(() => Object.assign(tabBadges, { overview: 0, conversation: 0, files: 0 }))

  it('shows counts on the review views and names them for screen readers', () => {
    Object.assign(tabBadges, { overview: 0, conversation: 3, files: 120 })
    const wrapper = mount(SideRail, { props: { meta, login: 'me' }, global: { stubs: { UserMenu: true } } })

    const overview = wrapper.get('[aria-label^="Overview"]')
    expect(overview.attributes('aria-label')).toBe('Overview')
    expect(overview.find('span').exists()).toBe(false)

    const conversation = wrapper.get('[aria-label^="Conversation"]')
    expect(conversation.attributes('aria-label')).toBe('Conversation (3 unresolved threads)')
    expect(conversation.get('span').text()).toBe('3')

    expect(wrapper.get('[aria-label^="Files changed"]').get('span').text()).toBe('99+')
  })
})

describe('SideRail proposed replies', () => {
  it('counts them on Conversation apart from the unresolved threads', () => {
    Object.assign(tabBadges, { conversation: 3 })
    proposalCount.value = 1
    const button = mount(SideRail, { props: { meta, login: 'me' }, global: { stubs: { UserMenu: true } } }).get('[aria-label^="Conversation"]')
    expect(button.attributes('aria-label')).toBe('Conversation (3 unresolved threads, 1 proposed reply)')
    expect(button.findAll('span').map((s) => s.text())).toEqual(['3', '1'])
    proposalCount.value = 0
    Object.assign(tabBadges, { conversation: 0 })
  })
})

describe('SideRail design grills', () => {
  const mountRail = (props: { hasGrills?: boolean; grills?: boolean }) =>
    mount(SideRail, { props: { meta: null, login: 'me', focused: false, ...props }, global: { stubs: { UserMenu: true } } })

  it('hides the button until a grill exists', () => {
    expect(mountRail({}).find('[aria-label="Design grills"]').exists()).toBe(false)
    expect(mountRail({ hasGrills: true }).find('[aria-label="Design grills"]').exists()).toBe(true)
  })

  it('keeps the button while its page is open', () => {
    expect(mountRail({ grills: true }).find('[aria-label="Design grills"]').exists()).toBe(true)
  })
})

describe('SideRail guided reviews', () => {
  const mountRail = (props: { hasGuides?: boolean; guides?: boolean }) =>
    mount(SideRail, { props: { meta: null, login: 'me', focused: false, ...props }, global: { stubs: { UserMenu: true } } })

  it('hides the button until a guided review exists', () => {
    expect(mountRail({}).find('[aria-label="Guided reviews"]').exists()).toBe(false)
    expect(mountRail({ hasGuides: true }).find('[aria-label="Guided reviews"]').exists()).toBe(true)
  })

  it('keeps the button while its page is open', () => {
    expect(mountRail({ guides: true }).find('[aria-label="Guided reviews"]').exists()).toBe(true)
  })
})

describe('SideRail inbox', () => {
  it('sits second, counts open items for screen readers, and opens the inbox', async () => {
    const wrapper = mount(SideRail, { props: { meta: null, login: 'me', inboxCount: 4, inbox: true, hasGuides: true, hasGrills: true }, global: { stubs: { UserMenu: true } } })
    const nav = wrapper.findAll('[aria-label="Pull requests"], [aria-label^="Inbox"], [aria-label="Guided reviews"], [aria-label="Design grills"]')
    expect(nav.map((b) => b.attributes('aria-label'))).toEqual(['Pull requests', 'Inbox (4 open)', 'Guided reviews', 'Design grills'])
    const inbox = wrapper.get('[aria-label^="Inbox"]')
    expect(inbox.attributes('aria-current')).toBe('page')
    expect(inbox.get('span').text()).toBe('4')
    await inbox.trigger('click')
    expect(wrapper.emitted('inbox')).toHaveLength(1)
  })

  it('hides the button while nothing is open', () => {
    const wrapper = mount(SideRail, { props: { meta: null, login: 'me', inboxCount: 0 }, global: { stubs: { UserMenu: true } } })
    expect(wrapper.find('[aria-label^="Inbox"]').exists()).toBe(false)
  })

  it('keeps the button, without a badge, while its page is open', () => {
    const wrapper = mount(SideRail, { props: { meta: null, login: 'me', inboxCount: 0, inbox: true }, global: { stubs: { UserMenu: true } } })
    expect(wrapper.get('[aria-label="Inbox"]').find('span').exists()).toBe(false)
  })
})
