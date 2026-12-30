import { CHANNELS, type Channel } from '../api/types'

/** "sms.body" belongs to SMS, and "audience" to no channel. */
export function channelOf(field: string | undefined): Channel | null {
  const name = field?.split('.')[0]
  return CHANNELS.find((c) => c === name) ?? null
}
