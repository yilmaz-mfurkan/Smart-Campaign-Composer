import type { ContentDelta, ContentStatus, Draft } from '../api/types'

export type DeltaResult = { result: 'added'; draft: Draft } | { result: 'ignored' } | { result: 'gap' }

/**
 * Adds a piece to the text that is being written. After a gap the text would be
 * wrong, so the caller has to connect again and gets the whole text so far.
 */
export function applyDelta(status: ContentStatus, draft: Draft | null, delta: ContentDelta): DeltaResult {
  // The channel was switched off, or a newer generation replaced this one.
  if (status !== 'generating' || !draft || delta.generation_id !== draft.generation_id) return { result: 'ignored' }
  if (delta.seq <= draft.last_seq) return { result: 'ignored' }
  if (delta.seq > draft.last_seq + 1) return { result: 'gap' }
  const text = { ...draft.text, [delta.field]: (draft.text[delta.field] ?? '') + delta.text }
  return { result: 'added', draft: { ...draft, last_seq: delta.seq, text } }
}
