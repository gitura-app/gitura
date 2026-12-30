import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vite-plus/test'
import { DeleteGuide, ListGuides } from '@/api/guide'
import type * as model from '@/types/model'
import GuideListPage from './GuideListPage.vue'

vi.mock('@/api/guide', () => ({ ListGuides: vi.fn(), DeleteGuide: vi.fn(async () => undefined) }))
vi.mock('@/lib/platform/events', () => ({ onEvent: () => () => {} }))

const guide: model.GuideReviewSummary = { id: 'g', title: 'Trips', status: 'open', agent: false, stops: 2, decided: 1, updated_at: '2026-01-01T00:00:00Z' }

beforeEach(() => vi.clearAllMocks())

it('says a failed load failed, and loads on Retry', async () => {
  vi.mocked(ListGuides).mockRejectedValueOnce(new Error('db: locked')).mockResolvedValueOnce([guide])
  const wrapper = mount(GuideListPage)
  await flushPromises()
  expect(wrapper.text()).not.toContain('No guided reviews yet')
  await wrapper.get('[role="alert"] button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('Trips')
})

it('asks before it deletes a review', async () => {
  vi.mocked(ListGuides).mockResolvedValue([guide])
  const wrapper = mount(GuideListPage, { attachTo: document.body })
  await flushPromises()
  await wrapper.get('[aria-label="Delete Trips"]').trigger('click')
  await flushPromises()
  expect(DeleteGuide).not.toHaveBeenCalled()
  ;[...document.body.querySelectorAll<HTMLElement>('[role="dialog"] button')].find((b) => b.textContent === 'Delete')?.click()
  await flushPromises()
  expect(DeleteGuide).toHaveBeenCalledExactlyOnceWith('g')
  wrapper.unmount()
})
