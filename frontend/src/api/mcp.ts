import { call } from '@/lib/platform/http'
import type * as model from '@/types/model'

/** The agents the user signed in to the server build's MCP endpoint, newest first. */
export function ListMCPSignIns(): Promise<model.MCPSignIn[]> {
  return call('GET', '/mcp/sign-ins')
}

/** Signs an agent out: its tokens stop working at once. */
export function RevokeMCPSignIn(id: number): Promise<void> {
  return call('DELETE', `/mcp/sign-ins/${id}`)
}
