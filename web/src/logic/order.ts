import type { Campaign, DeliveryEvent } from '../api/types'

interface Read {
  version: number
  read_at: string
}

/**
 * The version decides, and with equal versions the later read. A finished text does
 * not raise the version, so it arrives with the same one.
 */
export function isNewer(state: Read, current: Read): boolean {
  if (state.version !== current.version) return state.version > current.version
  const [seconds, fraction] = instant(state.read_at)
  const [currentSeconds, currentFraction] = instant(current.read_at)
  if (seconds !== currentSeconds) return seconds > currentSeconds
  return fraction > currentFraction
}

/** Date keeps only milliseconds, but Postgres returns microseconds. */
function instant(time: string): [seconds: number, fraction: string] {
  const fraction = /\.(\d+)/.exec(time)?.[1] ?? ''
  return [Date.parse(time.replace(/\.\d+/, '')), fraction.padEnd(9, '0')]
}

/**
 * Puts the counts of an event into the campaign. Counts of another version are left
 * out: the state of that version is on its way, and until then the rest of the screen
 * would be older than its version says.
 */
export function withDelivery(state: Campaign, event: DeliveryEvent): Campaign {
  if (event.version !== state.version || !isNewer(event, state)) return state
  return { ...state, read_at: event.read_at, delivery: event.delivery }
}
