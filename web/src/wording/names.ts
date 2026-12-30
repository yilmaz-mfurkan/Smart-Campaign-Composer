import type { CampaignStatus, Channel, Intent, MessageStatus } from '../api/types'
import type { IconName } from '../components/icons'

export const CHANNEL: Record<Channel, string> = { sms: 'SMS', email: 'Email' }
/** Inside a sentence. */
export const channelWord: Record<Channel, string> = { sms: 'SMS', email: 'email' }

export const MESSAGE_STATUS: Record<MessageStatus, string> = {
  sent: 'Accepted by provider',
  unknown: 'Not confirmed',
  failed: 'Failed',
  skipped: 'Skipped',
  sending: 'Sending now',
  pending: 'Waiting',
}

const CAMPAIGN_STATUS: Record<CampaignStatus, { label: string; icon: IconName }> = {
  analyzing: { label: 'Reading your brief', icon: 'spark' },
  needs_input: { label: 'Needs your answer', icon: 'edit' },
  analysis_failed: { label: 'Could not read the brief', icon: 'issue' },
  review: { label: 'In review', icon: 'edit' },
  sending: { label: 'Sending', icon: 'send' },
  completed: { label: 'Finished', icon: 'info' },
}

export function campaignStatus(status: CampaignStatus, unknown: number): { label: string; icon: IconName } {
  // The list says nothing about failed or skipped messages, so it never shows a check mark.
  if (status === 'completed' && unknown > 0) return { label: `Finished · ${unknown} not confirmed`, icon: 'info' }
  return Object.hasOwn(CAMPAIGN_STATUS, status) ? CAMPAIGN_STATUS[status] : { label: 'Open to see its status', icon: 'info' }
}

export const CONDITION: Record<string, string> = {
  city: 'City',
  abandoned_cart: 'Added to cart, no purchase since',
  added_to_cart: 'Added to cart',
  purchased: 'Purchased',
  not_purchased: 'No purchase',
  total_spent: 'Total spending',
  signed_up: 'Signed up',
}
export const TONE: Record<string, string> = { friendly: 'Friendly', formal: 'Formal', playful: 'Playful', urgent: 'Urgent' }
export const LANGUAGE: Record<string, string> = { tr: 'Turkish', en: 'English' }

const known = (names: Record<string, string>) => (code: string) => (Object.hasOwn(names, code) ? names[code]! : code)
export const toneName = known(TONE)
export const languageName = known(LANGUAGE)

/** Which AI is active. Unknown ones are not guessed. */
export const aiName = (llm: string | undefined) => ({ mock: 'Demo AI', claude: 'Claude' })[llm ?? '']

export const offerText = (i: Intent) => (i.offer.type === 'percent' ? `${i.offer.value}% off` : 'No offer')
/** "30% off · Turkish · Friendly" */
export const detailsText = (i: Intent) => [offerText(i), languageName(i.language), toneName(i.tone)].join(' · ')
