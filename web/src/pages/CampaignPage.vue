<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { send } from '../api'
import { ApiError } from '../api/error'
import { follow } from '../api/live'
import type { Act, Campaign } from '../api/types'
import { wasSaved } from '../logic/conflict'
import { isNewer, withDelivery } from '../logic/order'
import CampaignView from '../screens/CampaignView.vue'
import { errorText } from '../wording/problems'
import MessagePage from './MessagePage.vue'
import { loadConfig, loadList, unsentBrief } from './state'

const props = defineProps<{ id: string }>()
const router = useRouter()

const campaign = shallowRef<Campaign | null>(null)
/** The campaign does not exist. */
const gone = ref<ApiError | null>(null)
/** Nothing arrives at the moment. What was loaded before stays on the screen. */
const interrupted = ref<ApiError | null>(null)
let live: ReturnType<typeof follow> | undefined

/** States arrive from answers and from the stream, so an older one can come last. */
function apply(next: Campaign) {
  const current = campaign.value
  if (next.id !== props.id || (current && !isNewer(next, current))) return
  campaign.value = next
  if (current && (next.status !== current.status || next.title !== current.title)) void loadList()
}

watch(
  () => props.id,
  (id) => {
    live?.stop()
    campaign.value = gone.value = interrupted.value = null
    live = follow(id, {
      state: apply,
      delivery: (event) => campaign.value && (campaign.value = withDelivery(campaign.value, event)),
      gone: (error) => (gone.value = error),
      interrupted: (error) => {
        interrupted.value = error
        if (error) return
        void loadConfig() // the server may have been started with another LLM
        void loadList()
      },
    })
  },
  { immediate: true },
)
onBeforeUnmount(() => live?.stop())

const act: Act = async (action) => {
  const id = props.id
  try {
    apply(await send(id, action))
    await nextTick()
  } catch (e) {
    if (!(e instanceof ApiError)) throw e
    if (e.campaign) {
      apply(e.campaign)
      // The screen shows the newer state before it shows the error.
      await nextTick()
      if (wasSaved(e, action)) return
    } else if ((e.status === 0 || e.status >= 500) && id === props.id) {
      live?.retry() // nobody knows whether it was stored, so the state is loaded
    }
    throw e
  }
}

function reuse(brief: string) {
  unsentBrief.value = brief
  void router.push('/')
}
</script>

<template>
  <MessagePage v-if="gone" :text="errorText(gone)" />
  <CampaignView v-else-if="campaign" :campaign :act :interrupted="interrupted !== null" @reuse="reuse" @retry="live?.retry()" />
  <MessagePage v-else-if="interrupted" :text="errorText(interrupted)" can-retry @retry="live?.retry()" />
</template>
