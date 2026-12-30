<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { createCampaign } from '../api'
import BriefScreen from '../screens/BriefScreen.vue'
import { errorText, type ErrorText } from '../wording/problems'
import { config, loadList, unsentBrief } from './state'

const router = useRouter()
const busy = ref(false)
const error = ref<ErrorText | null>(null)

async function submit() {
  busy.value = true
  error.value = null
  try {
    const campaign = await createCampaign(unsentBrief.value)
    unsentBrief.value = ''
    void loadList()
    await router.push(`/campaigns/${campaign.id}`)
  } catch (e) {
    // Without an answer the campaign may exist, so the list is loaded first.
    await loadList()
    const { title } = errorText(e)
    error.value = { title, detail: 'Your brief is still here. Check the list of campaigns before you try again.' }
  } finally {
    busy.value = false
  }
}

function askBeforeReload(event: BeforeUnloadEvent) {
  if (unsentBrief.value.trim()) event.preventDefault()
}
onMounted(() => {
  document.title = 'New campaign · Composer'
  window.addEventListener('beforeunload', askBeforeReload)
})
onBeforeUnmount(() => window.removeEventListener('beforeunload', askBeforeReload))
</script>

<template>
  <BriefScreen v-model="unsentBrief" :examples="config?.examples ?? []" :busy :error @submit="submit" />
</template>
