import { describe, expect, it } from 'vite-plus/test'
import { prParam } from './prParam'

describe('prParam', () => {
  it('reads the pull request an address names', () => {
    expect(prParam('?pr=acme%2Fweb.app%2342')).toEqual({ owner: 'acme', repo: 'web.app', number: 42, title: '', state: '' })
  })

  it.each(['', '?pr=', '?pr=acme/web', '?pr=acme/web%23x', '?pr=acme/web/42', '?pr=../../x%231', '?pr=../local%231', '?pr=./x%231', '?pr=acme/..%231'])('ignores %s', (search) => {
    expect(prParam(search)).toBeNull()
  })

  it('keeps names that only start with a dot', () => {
    expect(prParam('?pr=acme/.github%231')?.repo).toBe('.github')
  })
})
