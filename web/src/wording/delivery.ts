import type { ChannelDelivery } from '../api/types'
import { time } from './format'
import { CHANNEL } from './names'

/** The time is only the next try, so this never promises that it works then. */
export function pausedText(d: ChannelDelivery, now = Date.now()): string {
  const until = d.paused_until
  const soon = !until || new Date(until).getTime() - now < 60_000
  return `${CHANNEL[d.channel]} is paused. It can resume ${soon ? 'in less than a minute' : `at ${time(until)}`}.`
}
