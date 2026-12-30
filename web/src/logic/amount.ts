/**
 * Reads an amount as it is typed in Turkish or English. It has one clear reading, or
 * it is malformed: joining the pieces of "20 00" could make an audience much larger.
 *
 * Three digits after a separator are always thousands, because an amount has at most
 * two decimals. Otherwise "2.000" could become 2 TL. Limits are checked by the server.
 */
export function parseAmount(text: string): number | 'empty' | 'malformed' {
  if (text.trim() === '') return 'empty'
  const typed = text.trim().replace(/\s*tl$/i, '')
  const plain = /^(0|[1-9]\d*)(?:[.,](\d{1,2}))?$/.exec(typed)
  if (plain) return Number(`${plain[1]}.${plain[2] ?? 0}`)
  // 2.000 or 2.000,50. The decimals need the other separator.
  const grouped = /^([1-9]\d{0,2}(?:([.,])\d{3})(?:\2\d{3})*)(?:(?!\2)[.,](\d{1,2}))?$/.exec(typed)
  if (!grouped) return 'malformed'
  return Number(`${grouped[1]!.replace(/[.,]/g, '')}.${grouped[3] ?? 0}`)
}
