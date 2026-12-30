<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Act, Campaign } from '../api/types'
import AnalysisScreen from './AnalysisScreen.vue'
import DeliveryScreen from './DeliveryScreen.vue'
import QuestionsScreen from './QuestionsScreen.vue'
import ReviewScreen from './ReviewScreen.vue'

const props = defineProps<{ campaign: Campaign; act: Act }>()
const emit = defineEmits<{ reuse: [brief: string] }>()

const root = ref<HTMLElement>()
/** Each phase has its own page. Sending and finished share one. */
const phase = computed(() => {
  const { status, clarification } = props.campaign
  if (status === 'needs_input' && clarification) return `questions ${clarification.id}`
  return status === 'completed' ? 'sending' : status
})

// A new page takes the focus. An ordinary update never does.
watch(
  () => `${props.campaign.id} ${phase.value}`,
  async () => {
    await nextTick()
    window.scrollTo(0, 0)
    root.value?.querySelector<HTMLElement>('h1')?.focus({ preventScroll: true })
  },
  { immediate: true },
)
watch(() => props.campaign.title, (title) => (document.title = `${title} · Composer`), { immediate: true })

const reuse = () => emit('reuse', props.campaign.brief)
</script>

<template>
  <div ref="root" :key="campaign.id">
    <QuestionsScreen v-if="campaign.status === 'needs_input' && campaign.clarification" :campaign :clarification="campaign.clarification" :act @reuse="reuse" />
    <ReviewScreen v-else-if="campaign.status === 'review'" :campaign :act @reuse="reuse" />
    <DeliveryScreen v-else-if="campaign.status === 'sending' || campaign.status === 'completed'" :campaign @reuse="reuse" />
    <AnalysisScreen v-else :campaign :act @reuse="reuse" />
  </div>
</template>
