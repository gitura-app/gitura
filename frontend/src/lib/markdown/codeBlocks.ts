import { marked, type Token, type Tokens } from 'marked'

/**
 * parseCodeBlocks splits a markdown comment body into alternating text and
 * fenced code block segments.
 *
 * Rules:
 *  - A fenced block (``` or ~~~) that nothing encloses produces a segment with type='code'.
 *  - One inside a list, quote or HTML element, or tagged "mermaid", stays in the text: cutting it out would
 *    break what encloses it, and MarkdownBody draws the diagrams.
 *  - Blocks with the language tag "run" (e.g. ```run) set isRun=true.
 *  - All other content is returned as type='text' segments.
 */

export interface TextSegment {
  type: 'text'
  content: string
}

export interface CodeSegment {
  type: 'code'
  lang: string
  content: string
  /** true when the fence tag is exactly "run" */
  isRun: boolean
}

export type BodySegment = TextSegment | CodeSegment

const isFence = (token: Token): token is Tokens.Code =>
  token.type === 'code' && token.codeBlockStyle !== 'indented' && token.lang?.toLowerCase() !== 'mermaid'

const isDef = (token: Token): token is Tokens.Def => token.type === 'def'

/** The indexes of the fences no HTML element encloses, such as a <details> opened in one token and closed in a later one. */
function unenclosedFences(tokens: Token[]): Set<number> {
  const marks = tokens.map((token, i): Token =>
    isFence(token) ? { type: 'html', raw: '', text: `<hr data-fence="${i}">`, block: true, pre: false } : token,
  )
  const doc = new DOMParser().parseFromString(marked.parser(marks), 'text/html')
  return new Set(Array.from(doc.querySelectorAll<HTMLElement>('body > hr[data-fence]'), (hr) => Number(hr.dataset.fence)))
}

/**
 * Splits a markdown string into text and code-fence segments.
 * Preserves original whitespace within each segment.
 */
export function parseCodeBlocks(markdown: string): BodySegment[] {
  const tokens = marked.lexer(markdown)
  const split = unenclosedFences(tokens)
  // Each text segment is rendered alone, so each needs the link definitions of the whole body.
  let defs = ''
  marked.walkTokens(tokens, (token) => {
    if (isDef(token)) defs += token.raw.trimEnd() + '\n'
  })
  const segments: BodySegment[] = []
  let text = ''
  let shows = false

  const flush = () => {
    if (shows) segments.push({ type: 'text', content: defs ? `${defs}\n${text}` : text })
    text = ''
    shows = false
  }

  tokens.forEach((token, i) => {
    if (isFence(token) && split.has(i)) {
      flush()
      const lang = token.lang ?? ''
      segments.push({ type: 'code', lang, content: token.text, isRun: lang.toLowerCase() === 'run' })
    } else {
      text += token.raw
      shows ||= !isDef(token) && token.type !== 'space'
    }
  })
  flush()

  return segments
}
