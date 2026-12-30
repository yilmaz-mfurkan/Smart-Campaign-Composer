import type { ChannelDelivery, MessageStatus } from '../api/types'

/** Finished results first, then what is still open. */
export const STATUS_ORDER: readonly MessageStatus[] = ['sent', 'unknown', 'failed', 'skipped', 'sending', 'pending']

export const messagesOf = (d: ChannelDelivery) => STATUS_ORDER.reduce((n, status) => n + d.counts[status], 0)
export const remainingOf = (d: ChannelDelivery) => d.counts.pending + d.counts.sending

export function totals(delivery: ChannelDelivery[]) {
  const sum = (of: (d: ChannelDelivery) => number) => delivery.reduce((n, d) => n + of(d), 0)
  return {
    messages: sum(messagesOf),
    accepted: sum((d) => d.counts.sent),
    remaining: sum(remainingOf),
    /** Never a part of the failed ones. */
    unknown: sum((d) => d.counts.unknown),
  }
}
