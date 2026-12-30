<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Act, Campaign } from '../api/types'
import NoticeBox from '../components/NoticeBox.vue'
import { unsentTexts, type Typed } from '../logic/questions'
import { time } from '../wording/format'
import AnalysisScreen from './AnalysisScreen.vue'
import DeliveryScreen from './DeliveryScreen.vue'
import QuestionsScreen from './QuestionsScreen.vue'
import ReviewScreen from './ReviewScreen.vue'

const props = defineProps<{ campaign: Campaign; act: Act; /** No live updates at the moment. */ interrupted?: boolean }>()
const emit = defineEmits<{ reuse: [brief: string]; retry: []; unsaved: [unsaved: boolean] }>()

const root = ref<HTMLElement>()
/**
 * An open edit keeps the review on the screen, also if somebody else approves the
 * campaign. Otherwise the text would disappear while it is being typed.
 */
const editing = ref(false)
/** Each phase has its own page. Sending and finished share one. */
const phase = computed(() => {
  const { status, clarification } = props.campaign
  if (editing.value) return 'review'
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

/** Own texts by the ID of their questions, which can be answered somewhere else first. */
const typed = ref<Record<string, Typed>>({})
const unsent = computed(() =>
  Object.values(typed.value)
    .filter((t) => t.id !== props.campaign.clarification?.id)
    .flatMap((t) => unsentTexts(t, props.campaign.history)),
)

const reuse = () => emit('reuse', props.campaign.brief)
</script>

<template>
  <div ref="root" :key="campaign.id">
    <div v-if="interrupted || unsent.length > 0" class="frame notices">
      <NoticeBox
        v-if="interrupted"
        kind="warning"
        role="status"
        title="Live updates are interrupted"
        :detail="`Last update ${time(campaign.read_at)}.${campaign.status === 'sending' ? ' Sending continues.' : ''}`"
      >
        <template #actions><button type="button" class="button" @click="emit('retry')">Try now</button></template>
      </NoticeBox>
      <NoticeBox v-if="unsent.length > 0" kind="neutral" role="status" title="The questions changed before your answer was sent">
        <p v-for="text in unsent" :key="text" class="written">“{{ text }}”</p>
        <template #actions><button type="button" class="button" @click="typed = {}">Dismiss</button></template>
      </NoticeBox>
    </div>
    <ReviewScreen v-if="phase === 'review'" :campaign :act @reuse="reuse" @editing="editing = $event" />
    <QuestionsScreen
      v-else-if="campaign.status === 'needs_input' && campaign.clarification"
      :campaign
      :clarification="campaign.clarification"
      :act
      @reuse="reuse"
      @typed="typed[$event.id] = $event"
    />
    <DeliveryScreen v-else-if="campaign.status === 'sending' || campaign.status === 'completed'" :campaign @reuse="reuse" />
    <AnalysisScreen v-else :campaign :act @reuse="reuse" @unsaved="emit('unsaved', $event)" />
  </div>
</template>

<style scoped>
.notices {
  display: grid;
  gap: 8px;
  padding-top: 16px;
}
</style>
