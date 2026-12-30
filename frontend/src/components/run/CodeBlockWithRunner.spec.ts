import { expect, it, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import { REVIEW_TARGET } from '@/composables/useReviewTarget'
import CodeBlockWithRunner from './CodeBlockWithRunner.vue'

vi.mock('@/bindings/app/internal/app/desktop', () => ({ RunCommands: vi.fn() }))

it('keeps a language tag that starts with a tilde out of the fence', () => {
  const w = mount(CodeBlockWithRunner, {
    props: { lang: '~~~', content: 'hello', isRun: false, commands: [] },
    global: { provide: { [REVIEW_TARGET]: () => ({ local: 4, path: '/repo' }) } },
  })
  expect(w.get('pre code').text()).toBe('hello')
})

it('highlights the code, whatever fences it holds, with a copy button and one run menu', async () => {
  const content = 'const a = `x`\n~~~\n```'
  const w = mount(CodeBlockWithRunner, {
    props: { lang: 'ts', content, isRun: false, commands: [{ name: 'fix', command: 'echo' }] },
    global: { provide: { [REVIEW_TARGET]: () => ({ local: 4, path: '/repo' }) } },
  })
  await w.vm.$nextTick()
  expect(w.get('pre code.language-ts').text()).toBe(content)
  expect(w.find('.hljs-keyword').exists()).toBe(true)
  expect(w.find('.copy-btn').exists()).toBe(true)
  expect(w.findAll('[aria-label="Run with a different command"]')).toHaveLength(1)
})
