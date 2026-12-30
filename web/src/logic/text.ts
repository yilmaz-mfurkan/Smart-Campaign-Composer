/** Code points after NFC, like the backend counts. `.length` counts "👍" as two. */
export function length(text: string): number {
  return [...text.normalize('NFC')].length
}

export const LIMITS = { brief: 2000, answer: 500, goal: 200, sms: 160, subject: 80, email: 3000 } as const
