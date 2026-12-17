import { describe, expect, it } from 'vite-plus/test'

const sources = import.meta.glob<string>(['../../**/*.{ts,vue}', '!../../bindings/**', '!../../**/*.spec.ts', '!./desktop.ts'], {
  query: '?raw',
  import: 'default',
  eager: true,
})
// A value import of either loads the Wails runtime into a server build's tab; `import type` is erased.
const staticWails = /^import\s+(?!type\b)[^;]*?from\s+'(@wailsio\/runtime|@\/bindings\/app\/internal\/app\/[^']+)'/m

describe('desktop', () => {
  it('is the only module that imports the Wails runtime or bindings', () => {
    expect(Object.keys(sources).length).toBeGreaterThan(50)
    const offenders = Object.entries(sources).filter(([, code]) => staticWails.test(code)).map(([path]) => path)
    expect(offenders).toEqual([])
  })
})
