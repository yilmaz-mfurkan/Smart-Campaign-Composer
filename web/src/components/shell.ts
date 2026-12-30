import type { InjectionKey, Ref } from 'vue'
import type { CampaignListItem } from '../api/types'

export type ListState = { kind: 'loading' } | { kind: 'failed' } | { kind: 'ready'; items: CampaignListItem[] }

/** What a page header needs to bring the campaign list back. */
export const RAIL: InjectionKey<{ collapsed: Ref<boolean>; open: () => void }> = Symbol('rail')
