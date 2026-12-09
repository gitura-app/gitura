import { call, seg } from '@/lib/http'
import type * as model from '@/types/model'

const grill = (id: string) => `/grills/${seg(id)}`

/** The design grill an agent asked to show, once; '' when none. */
export function TakeGrillOpen(): Promise<string> {
  return call('POST', '/grills/take-open')
}

/** Every design grill, most recently changed first. */
export function ListGrills(): Promise<model.GrillSummary[]> {
  return call('GET', '/grills')
}

/** A design grill with its questions, discussions, visual and staged changes. */
export function GetGrill(id: string): Promise<model.GrillSession> {
  return call('GET', grill(id))
}

/** Removes a design grill. */
export function DeleteGrill(id: string): Promise<void> {
  return call('DELETE', grill(id))
}

/** Adds an answer, note, defer or visual feedback to what waits to be sent. */
export function StageGrillAction(id: string, action: model.GrillAction): Promise<void> {
  return call('POST', `${grill(id)}/staged`, action)
}

/** Drops one staged change. */
export function UnstageGrillAction(id: string, actionID: string): Promise<void> {
  return call('DELETE', `${grill(id)}/staged/${seg(actionID)}`)
}

/** Drops every staged change on a question. */
export function DiscardGrillQuestion(id: string, questionID: string): Promise<void> {
  return call('DELETE', `${grill(id)}/questions/${seg(questionID)}/staged`)
}

/** Sends the staged changes to the agent; finish adds a request to write the design doc and end the grill. */
export function SendGrill(id: string, finish: boolean): Promise<void> {
  return call('POST', `${grill(id)}/send`, { finish })
}

/** Sends one question about a grill question to the agent at once. */
export function AskGrill(id: string, questionID: string, text: string): Promise<void> {
  return call('POST', `${grill(id)}/questions/${seg(questionID)}/ask`, { text })
}

/** Asks the agent to compare a question's options. */
export function ExploreGrill(id: string, questionID: string): Promise<void> {
  return call('POST', `${grill(id)}/questions/${seg(questionID)}/explore`)
}

/** Asks the agent to draw the grill's visual, or redraw it with the latest decisions. */
export function VisualizeGrill(id: string): Promise<void> {
  return call('POST', `${grill(id)}/visualize`)
}

/** Records whether the agent should draw and research in a subagent. */
export function SetGrillSubagent(id: string, on: boolean): Promise<void> {
  return call('PUT', `${grill(id)}/subagent`, { on })
}

/** A grill's design doc as markdown, read from the desktop's disk; the server build has no route for it. */
export function GrillDoc(id: string): Promise<string> {
  return call('GET', `${grill(id)}/doc`)
}
