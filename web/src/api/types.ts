// Names for the shapes of the contract. `contract.ts` is generated from
// `api/openapi.yaml` with `npm run types`, and `npm test` fails if it is outdated.
// Nothing outside of this folder imports it, so a change of the contract stays here.
import type { components } from './contract'

type Schemas = components['schemas']

export type Channel = Schemas['Channel']

export type Condition = Schemas['Condition']
export type Rule = Schemas['Rule']
export type Intent = Schemas['Intent']
export type Assumption = Schemas['Assumption']

export type Clarification = Schemas['Clarification']
export type Question = Schemas['Question']
export type Option = Schemas['Option']
export type Counts = Schemas['Counts']
/** The audience of one combination of answers. A missing row has no number. */
export type CombinationCount = Counts['combinations'][number]
export type Submission = Schemas['Submission']
export type Round = Schemas['Round']

/** `code` is open. An unknown one gets a general text. */
export type Problem = Schemas['Problem']
export type Warning = Schemas['Warning']
export type Length = Schemas['Length']

export type Message = Schemas['Message']
export type Snapshot = Schemas['Snapshot']
export type Preview = Schemas['Preview']
export type MessageStatus = keyof Schemas['DeliveryCounts']
export type ChannelDelivery = Schemas['ChannelDelivery']

export type CampaignStatus = Schemas['CampaignStatus']
export type Campaign = Schemas['Campaign']
export type CampaignListItem = Schemas['CampaignListItem']
export type Config = Schemas['Config']
export type ApprovalRequest = Schemas['ApprovalRequest']

export type DeliveryEvent = Schemas['DeliveryEvent']

// Marked in the contract as `x-may-change`: content (5c) and live text (5d).
export type ChannelState = Schemas['ChannelState']
export type ContentStatus = ChannelState['status']
export type Draft = Schemas['Draft']
/** Piece of a text. It is not sent before 5d, so nothing listens to it yet. */
export type ContentDelta = Schemas['ContentDelta']

/**
 * Everything a person can do with a campaign. Screens only describe the change, and
 * the page sends it. `version` is the one that was on the screen.
 */
export type Action =
  | { type: 'approve'; request: ApprovalRequest }
  | ({ version: number } & (
      | { type: 'analyze' }
      | { type: 'answer'; submission: Submission }
      /** Rule and intent are both needed after a failed analysis. */
      | { type: 'edit'; rule?: Rule; intent?: Intent }
      | { type: 'save_message'; channel: Channel; message: Message }
      | { type: 'select_channels'; channels: Channel[] }
      | { type: 'write'; channel: Channel; shorten: boolean }
      /** Says that a text also fits the current audience and details. */
      | { type: 'keep'; channel: Channel }
      | { type: 'count_again' }
    ))

/** Resolves when the server accepted the change, and throws an ApiError if not. */
export type Act = (action: Action) => Promise<void>
