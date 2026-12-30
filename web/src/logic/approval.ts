import type { ApprovalRequest, Campaign, Channel, Problem, Warning } from '../api/types'
import { channelOf } from './fields'

export interface ApprovalInput {
  blockers: Problem[]
  warnings: Warning[]
  /** Codes that were accepted for the current snapshot. */
  acknowledged: string[]
  saving: boolean
  /** Something on the screen is not stored. */
  unsaved: boolean
  /** Channels with an open question about replacing their text. */
  asking: Channel[]
}

export type Hold =
  | { kind: 'problems'; problems: Problem[] }
  | { kind: 'writing'; channels: Channel[] }
  | { kind: 'saving' }
  | { kind: 'unsaved' }
  | { kind: 'asking'; channels: Channel[] }
  | { kind: 'acknowledge'; warnings: Warning[] }

/**
 * Why the campaign cannot be approved now, or null. It uses the blockers of the API
 * and never the notices on the screen, because an open question can cover one.
 */
export function approvalHold(i: ApprovalInput): Hold | null {
  // Writing ends by itself, so it is no issue to fix.
  const problems = i.blockers.filter((b) => b.code !== 'generation_in_progress')
  if (problems.length > 0) return { kind: 'problems', problems: joinMissing(problems) }
  if (i.blockers.length > 0)
    return { kind: 'writing', channels: i.blockers.map((b) => channelOf(b.field)).filter((c) => c !== null) }
  if (i.saving) return { kind: 'saving' }
  if (i.unsaved) return { kind: 'unsaved' }
  if (i.asking.length > 0) return { kind: 'asking', channels: i.asking }
  const warnings = i.warnings.filter((w) => w.requires_acknowledgement && !i.acknowledged.includes(w.code))
  if (warnings.length > 0) return { kind: 'acknowledge', warnings }
  return null
}

/** An email without text misses its subject and its message, and one text brings both. */
export function joinMissing(problems: Problem[]): Problem[] {
  const isPart = (p: Problem) => p.code === 'content_missing' && (p.field === 'email.subject' || p.field === 'email.body')
  if (problems.filter(isPart).length < 2) return problems
  return problems.filter((p) => !isPart(p) || p.field === 'email.subject').map((p) => (isPart(p) ? { ...p, field: 'email' } : p))
}

/** Everything the marketer sees, so the server can compare it with what is stored. */
export function approvalRequest(c: Campaign, acknowledged: string[]): ApprovalRequest {
  if (!c.rule || !c.intent || !c.snapshot) throw new Error('a campaign in review has a rule, an intent and a snapshot')
  const selected = c.channels.filter((s) => s.selected)
  return {
    version: c.version,
    snapshot_id: c.snapshot.id,
    // Exactly the codes that require it. The server rejects an additional one.
    acknowledged: c.warnings.filter((w) => w.requires_acknowledgement && acknowledged.includes(w.code)).map((w) => w.code),
    rule: c.rule,
    intent: c.intent,
    channels: selected.map((s) => s.channel),
    messages: Object.fromEntries(selected.flatMap((s) => (s.message ? [[s.channel, s.message]] : []))),
  }
}
