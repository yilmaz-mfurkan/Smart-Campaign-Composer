<script setup lang="ts">
// Shows every screen in its main states. A change is not simulated. The page only
// prints what would be sent, so nothing here has to imitate the server.
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ApiError } from '../api/error'
import type { Act } from '../api/types'
import AppShell from '../components/AppShell.vue'
import BriefScreen from '../screens/BriefScreen.vue'
import CampaignView from '../screens/CampaignView.vue'
import { campaignList, config, sampleProblems, states } from './fixtures'

const props = defineProps<{ state?: string }>()
const router = useRouter()

const current = computed(() => states[props.state ?? ''] ?? states.brief!)
const key = computed(() => (states[props.state ?? ''] ? props.state! : 'brief'))
const groups = computed(() => Object.groupBy(Object.entries(states), ([, s]) => s.group))
const list = computed(() => ({ kind: 'ready' as const, items: key.value === 'brief' ? [] : campaignList(current.value.campaign) }))

const brief = ref('')
const answer = ref<'accepts' | 'unreachable' | 'invalid' | 'conflict'>('accepts')
const sent = ref('')
watch(key, () => (sent.value = ''))

const pause = () => new Promise((resolve) => setTimeout(resolve, 700))
const act: Act = async (action) => {
  sent.value = JSON.stringify(action, null, 2)
  await pause()
  if (answer.value === 'unreachable') throw new ApiError(0, { code: 'server_unreachable' })
  if (answer.value === 'invalid') throw new ApiError(422, { code: 'invalid_input' }, undefined, sampleProblems(action))
  if (answer.value === 'conflict') throw new ApiError(409, { code: 'version_conflict' }, current.value.campaign)
}
function reuse(text: string) {
  brief.value = text
  void router.push('/dev/brief')
}
</script>

<template>
  <AppShell :list :current="current.campaign?.id" :llm="config.llm" :link="() => `/dev/${key}`">
    <CampaignView v-if="current.campaign" :key="key" :campaign="current.campaign" :act :interrupted="current.interrupted" @reuse="reuse" />
    <BriefScreen v-else v-model="brief" :examples="key === 'brief' ? config.examples : []" :busy="false" :error="null" @submit="sent = brief" />
  </AppShell>
  <aside class="dev">
    <details>
      <summary>Dev: {{ current.group }} · {{ current.name }}</summary>
      <select :value="key" aria-label="State" @change="router.push(`/dev/${($event.target as HTMLSelectElement).value}`)">
        <optgroup v-for="(entries, group) in groups" :key="group" :label="group">
          <option v-for="[id, s] in entries" :key="id" :value="id">{{ s.name }}</option>
        </optgroup>
      </select>
      <select v-model="answer" aria-label="Answer of the server">
        <option value="accepts">Server accepts, and nothing changes here</option>
        <option value="unreachable">Server can’t be reached</option>
        <option value="invalid">Server finds invalid values</option>
        <option value="conflict">Somebody else changed the campaign</option>
      </select>
      <pre v-if="sent">{{ sent }}</pre>
    </details>
  </aside>
</template>

<style scoped>
.dev {
  position: fixed;
  z-index: 10;
  right: 8px;
  bottom: 8px;
  max-width: min(420px, 94vw);
  padding: 6px 10px;
  border: 1px dashed #6f897d;
  border-radius: 9px;
  background: #fffffff2;
  font-size: 12px;
}
select {
  display: block;
  width: 100%;
  margin: 6px 0;
}
pre {
  max-height: 40vh;
  overflow: auto;
  white-space: pre-wrap;
}
</style>
