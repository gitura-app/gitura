import { describe, it, expect } from 'vite-plus/test'
import { parseCodeBlocks } from './codeBlocks'

const FENCE = '```ts\nconst a = 1\n```'
const code = { type: 'code', lang: 'ts', content: 'const a = 1', isRun: false }
const text = (content: string) => ({ type: 'text', content })

describe('parseCodeBlocks', () => {
  it('cuts out a fence before, between and after prose', () => {
    expect(parseCodeBlocks(`${FENCE}\n\nfirst\n\n${FENCE}\nlast\n${FENCE}`)).toEqual([
      code,
      text('\n\nfirst\n\n'),
      code,
      text('last\n'),
      code,
    ])
  })

  it('marks a run fence and takes tildes and longer fences', () => {
    expect(parseCodeBlocks('Try:\n~~~run\nls\n~~~')).toEqual([text('Try:\n'), { type: 'code', lang: 'run', content: 'ls', isRun: true }])
    expect(parseCodeBlocks('Try:\n````md\n```\nx\n```\n````')[1]).toMatchObject({ lang: 'md', content: '```\nx\n```' })
  })

  it.each([
    ['a list', `Steps:\n\n- one\n\n  ${FENCE.replaceAll('\n', '\n  ')}\n\n- two`],
    ['a quote', `He said:\n\n> ${FENCE.replaceAll('\n', '\n> ')}`],
    ['a <details>', `See:\n\n<details>\n<summary>Log</summary>\n\n${FENCE}\n\n</details>\n`],
    ['a table cell', `<table><tr><td>\n\n${FENCE}\n\n</td></tr></table>\n`],
    ['a comment', `Hi\n\n<!--\n${FENCE}\n-->\n`],
    ['an unclosed <details>', `<details>\n\n${FENCE}\n\nrest`],
  ])('leaves a fence inside %s in its text', (_, body) => {
    expect(parseCodeBlocks(body)).toEqual([text(body)])
  })

  it('cuts out a fence after a closed <details>', () => {
    expect(parseCodeBlocks(`<details>\n\n${FENCE}\n\n</details>\n\n${FENCE}`)).toEqual([
      text(`<details>\n\n${FENCE}\n\n</details>\n\n`),
      code,
    ])
  })

  it('runs an unclosed fence to the end of the comment', () => {
    expect(parseCodeBlocks('Look:\n\n```ts\nconst a = 1\n')).toEqual([text('Look:\n\n'), code])
  })

  it('leaves a mermaid diagram in the text', () => {
    const body = 'Flow:\n\n```mermaid\ngraph TD\n```\n'
    expect(parseCodeBlocks(body)).toEqual([text(body)])
  })

  it('gives each text the link definitions of the whole comment', () => {
    expect(parseCodeBlocks(`See [docs].\n\n${FENCE}\n\nand [docs]\n\n[docs]: https://example.com`)).toEqual([
      text('[docs]: https://example.com\n\nSee [docs].\n\n'),
      code,
      text('[docs]: https://example.com\n\n\n\nand [docs]\n\n[docs]: https://example.com'),
    ])
    expect(parseCodeBlocks(`> [docs]: https://example.com\n\n${FENCE}\n\nsee [docs]`)[2]).toEqual(text('[docs]: https://example.com\n\n\n\nsee [docs]'))
  })

  it('keeps a definition where it separates two lists, and shows no text for definitions alone', () => {
    const lists = '1. first\n\n[docs]: https://example.com\n\n1. second'
    expect(parseCodeBlocks(lists)).toEqual([text(`[docs]: https://example.com\n\n${lists}`)])
    expect(parseCodeBlocks(`${FENCE}\n\n[docs]: https://example.com\n`)).toEqual([code])
  })
})
