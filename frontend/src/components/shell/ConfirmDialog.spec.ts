import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vite-plus/test'
import ConfirmDialog from './ConfirmDialog.vue'

it('stays open and locked while the action runs, then says why it failed', async () => {
  let fail: (err: Error) => void = () => {}
  const action = vi.fn(() => new Promise<void>((_, reject) => (fail = reject)))
  const wrapper = mount(ConfirmDialog, { props: { open: true, title: 'Delete it?', confirm: 'Delete', action }, attachTo: document.body })
  await flushPromises()
  const button = (label: string) => [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')].find((b) => b.textContent?.includes(label))
  button('Delete')?.click()
  await flushPromises()
  expect(button('Cancel')?.disabled).toBe(true)
  button('Close')?.click()
  await flushPromises()
  expect(wrapper.emitted('update:open')).toBeUndefined()

  fail(new Error('github: 502'))
  await flushPromises()
  expect(document.body.querySelector('[role="alert"]')?.textContent).toBe('GitHub: 502')
  button('Cancel')?.click()
  await flushPromises()
  expect(wrapper.emitted('update:open')).toEqual([[false]])
  wrapper.unmount()
})
