// The shapes of the API. `api/openapi.yaml` does not exist yet, so a part of this
// is guessed. Every guess is marked and listed in CONTRACT-ASSUMPTIONS.md. When the
// contract arrives, this file is replaced by generated types.

export type Channel = 'sms' | 'email'
export const CHANNELS: readonly Channel[] = ['sms', 'email']

// ---------------------------------------------------------------------------
// Fixed: internal/campaign/dialog.go, internal/segment, internal/content
// ---------------------------------------------------------------------------

/** One condition of a rule. Which values it has depends on the type. */
export interface Condition {
  type: string
  in?: string[]
  within_days?: number
  min?: number
  max?: number
}

export interface Rule {
  scope: 'SEGMENT' | 'ALL_CUSTOMERS'
  conditions?: Condition[]
}

export interface Assumption {
  condition: string
  field: string
  value: string | number
}

export interface Intent {
  offer: { type: 'none' | 'percent'; value?: number }
  tone: string
  language: 'tr' | 'en'
  message_goal: string
}

export interface Clarification {
  id: string
  round: number
  conditions: Condition[]
  assumptions: Assumption[] | null
  channels: Channel[]
  intent: Intent
  offer: { status: string; quote?: string; source?: string; values?: number[] }
  questions: Question[]
  counts?: Counts | null
}

/** Every combination of answers, counted at the same moment. */
export interface Counts {
  reference_time: string
  customers: number
  combinations: CombinationCount[]
}

/** The audience of one combination of answers. A missing row has no number. */
export interface CombinationCount {
  choice: Record<string, string>
  matched: number
  sms: number
  email: number
}


export interface Question {
  id: string
  kind: string
  code?: string
  text?: string
  quote?: string
  criteria?: string[]
  options: Option[]
  /** null: nothing is preselected. */
  recommended: { option: string; reason: string; quote: string } | null
}

export interface Option {
  id: string
  code?: string
  label?: string
  detail?: string
  percent?: number
  conditions?: Condition[]
  assumptions?: Assumption[]
}

export interface Answer {
  question: string
  option?: string
  text?: string
}

export interface Submission {
  clarification_id: string
  answers: Answer[]
  rule?: Rule
}

/** One finished round, exactly as it was asked and answered. */
export interface Round {
  clarification: Clarification
  submission: Submission
  answered_at: string
}

// ---------------------------------------------------------------------------
// Fixed: docs/ARCHITECTURE.md, section 7
// ---------------------------------------------------------------------------

export interface Problem {
  code: string
  field?: string
  meta?: Record<string, unknown>
}

export interface Warning extends Problem {
  requires_acknowledgement: boolean
}

export interface Length {
  field: string
  limit: number
  longest: number
  too_long: number
  empty: number
}

// ---------------------------------------------------------------------------
// Fixed in meaning (sections 3, 7, 8 and 11), guessed in form
// ---------------------------------------------------------------------------

export type CampaignStatus =
  | 'analyzing'
  | 'needs_input'
  | 'analysis_failed'
  | 'review'
  | 'sending'
  | 'completed'

export type ContentStatus = 'empty' | 'generating' | 'ready' | 'incomplete' | 'failed'
export type MessageStatus = 'pending' | 'sending' | 'sent' | 'failed' | 'skipped' | 'unknown'

/** The text of one channel. Only an email has a subject. */
export interface Message {
  subject?: string
  body: string
}

/** The text that is being written. It never replaces the stored text. */
export interface Draft {
  generation_id: string
  last_seq: number
  text: Partial<Message>
  /** Why the text is written a second time, such as `offer_mismatch`. */
  reason?: string
}

export interface ChannelState {
  channel: Channel
  selected: boolean
  status: ContentStatus
  recipients: number
  message: Message | null
  /** Why the last attempt failed. Can be set while an earlier text exists. */
  error: Problem | null
  /** Set while the text was written for other values. */
  stale: { changed: string[]; rule: Rule; intent: Intent } | null
  previews: Preview[]
  draft: Draft | null
}

/** A text as one invented customer would get it. */
export interface Preview {
  customer: { first_name: string; last_name: string; city: string }
  message: Message
}

export interface Snapshot {
  id: number
  matched: number
  customers: number
  sms: number
  email: number
  counted_at: string
  expires_at: string
}

export interface ChannelDelivery {
  channel: Channel
  counts: Record<MessageStatus, number>
}

export interface Campaign {
  id: string
  version: number
  read_at: string
  status: CampaignStatus
  title: string
  brief: string
  created_at: string
  approved_at: string | null
  /** Why the analysis failed. */
  error: Problem | null

  clarification: Clarification | null
  history: Round[]

  rule: Rule | null
  intent: Intent | null
  offer_evidence: { quote: string; source: string } | null
  assumptions: Assumption[]
  unsupported: string[]
  snapshot: Snapshot | null
  channels: ChannelState[]

  blockers: Problem[]
  warnings: Warning[]
  lengths: Length[]

  delivery: ChannelDelivery[]
}

export interface CampaignListItem {
  id: string
  title: string
  status: CampaignStatus
  created_at: string
  /** Number of messages whose result is not known. */
  unknown_count: number
}

export interface Config {
  llm: string
  demo_tools: boolean
  examples: { title: string; brief: string }[]
}

export interface ApprovalRequest {
  version: number
  snapshot_id: number
  acknowledged: string[]
  rule: Rule
  intent: Intent
  channels: Channel[]
  messages: Partial<Record<Channel, Message>>
}

/** Piece of a text, as the event `content_delta` carries it. */
export interface ContentDelta {
  channel: Channel
  generation_id: string
  seq: number
  field: 'subject' | 'body'
  text: string
}

/**
 * Everything a person can do with a campaign. Screens only describe the change.
 * The page that shows them sends it.
 */
export type Action =
  | { type: 'analyze' }
  | { type: 'answer'; submission: Submission }
  /** Rule and intent are both needed after a failed analysis. */
  | { type: 'edit'; version: number; rule?: Rule; intent?: Intent }
  | { type: 'save_message'; version: number; channel: Channel; message: Message }
  | { type: 'select_channels'; version: number; channels: Channel[] }
  | { type: 'write'; version: number; channel: Channel; shorten: boolean }
  | { type: 'count_again'; version: number }
  | { type: 'approve'; request: ApprovalRequest }

/** Resolves when the server accepted the change, and throws an ApiError if not. */
export type Act = (action: Action) => Promise<void>
