import { ref, shallowRef } from 'vue'
import { getConfig, listCampaigns } from '../api'
import type { Config } from '../api/types'
import type { ListState } from '../components/shell'

/** An unsent brief stays while the marketer looks at other campaigns. */
export const unsentBrief = ref('')

/** null if it could not be loaded. The brief works without it, and no AI is guessed. */
export const config = shallowRef<Config | null>(null)
export async function loadConfig() {
  try {
    config.value = await getConfig()
  } catch {
    config.value = null
  }
}

export const list = shallowRef<ListState>({ kind: 'loading' })
let requested = 0
export async function loadList() {
  const mine = ++requested
  let next: ListState
  try {
    next = { kind: 'ready', items: await listCampaigns() }
  } catch {
    // An old list is better than none.
    next = list.value.kind === 'ready' ? list.value : { kind: 'failed' }
  }
  if (mine === requested) list.value = next
}

const REFRESH = 10_000
/** Loads the list again while a campaign changes without the marketer. */
export function watchList(): () => void {
  const timer = setInterval(() => {
    const changing = list.value.kind === 'ready' && list.value.items.some((c) => c.status === 'analyzing' || c.status === 'sending')
    if (changing && document.visibilityState === 'visible') void loadList()
  }, REFRESH)
  return () => clearInterval(timer)
}
