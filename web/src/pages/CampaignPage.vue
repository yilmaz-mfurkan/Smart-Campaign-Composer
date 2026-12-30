<script setup lang="ts">
import { ref, shallowRef, watch } from 'vue'
import { useRouter } from 'vue-router'
import { getCampaign } from '../api'
import { ApiError } from '../api/error'
import type { Act, Campaign } from '../api/types'
import CampaignView from '../screens/CampaignView.vue'
import { errorText } from '../wording/problems'
import MessagePage from './MessagePage.vue'
import { unsentBrief } from './state'

const props = defineProps<{ id: string }>()
const router = useRouter()

const campaign = shallowRef<Campaign | null>(null)
const error = ref<unknown>(null)

async function load() {
  const id = props.id
  error.value = null
  try {
    const loaded = await getCampaign(id)
    if (id === props.id) campaign.value = loaded // the marketer may have opened another one
  } catch (e) {
    if (id === props.id) error.value = e
  }
}
watch(
  () => props.id,
  () => {
    campaign.value = null
    void load()
  },
  { immediate: true },
)

// Changes need the contract (checkpoint F2). Until then every one is refused, so
// that the page never looks as if something had been saved.
const act: Act = async () => {
  throw new ApiError(0, { code: 'not_connected' })
}

function reuse(brief: string) {
  unsentBrief.value = brief
  void router.push('/')
}
</script>

<template>
  <CampaignView v-if="campaign" :campaign :act @reuse="reuse" />
  <MessagePage v-else-if="error" :text="errorText(error)" :can-retry="!(error instanceof ApiError && error.status === 404)" @retry="load" />
</template>
