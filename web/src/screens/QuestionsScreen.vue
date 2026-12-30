<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Act, Assumption, Campaign, Clarification, Question } from '../api/types'
import AnswerCard from '../components/AnswerCard.vue'
import AppIcon from '../components/AppIcon.vue'
import BriefDialog from '../components/BriefDialog.vue'
import MainButton from '../components/MainButton.vue'
import NoticeBox from '../components/NoticeBox.vue'
import RailButton from '../components/RailButton.vue'
import SentenceText from '../components/SentenceText.vue'
import {
  answersOf, audienceQuestions, countOf, firstOpen, initialSelection, isConfirmation, isLastRound, isOwnText,
  openQuestions, ownTextAllowed, type Selection,
} from '../logic/questions'
import { length, LIMITS } from '../logic/text'
import { count, join, number, time } from '../wording/format'
import { CHANNEL, channelWord, languageName, toneName } from '../wording/names'
import { errorText, type ErrorText } from '../wording/problems'
import { optionText, questionText } from '../wording/questions'
import { assumptionText, conditionsText } from '../wording/rule'

const props = defineProps<{ campaign: Campaign; clarification: Clarification; act: Act }>()
const emit = defineEmits<{ reuse: [] }>()

const c = computed(() => props.clarification)
const selection = ref<Selection>({})
/** An own text that was never sent because the questions changed. */
const unsent = ref<string[]>([])
const sent = ref(false)
const busy = ref(false)
const error = ref<ErrorText | null>(null)

// Selections belong to one round. Its ID decides, because q1 can exist in every round.
watch(
  () => c.value.id,
  (_, before) => {
    unsent.value =
      before && !sent.value ? Object.values(selection.value).flatMap((s) => (isOwnText(s) && s.text.trim() ? [s.text] : [])) : []
    selection.value = initialSelection(c.value)
    sent.value = false
    error.value = null
  },
  { immediate: true },
)

const single = computed(() => c.value.questions.length === 1)
const confirms = computed(() => c.value.questions.some((q) => q.code === 'confirm_understanding'))
const assumed = (list: Assumption[] | null | undefined) => (list?.length ? join(list.map(assumptionText)) : undefined)

const usesOwnText = computed(() => c.value.questions.some((q) => isOwnText(selection.value[q.id])))
const rows = computed(() => props.campaign.combination_counts?.rows ?? [])
function optionCount(q: Question, option: string): string | undefined {
  if (q.kind !== 'audience') return undefined
  const row = countOf(c.value, rows.value, selection.value, { [q.id]: option })
  return row ? number(row.matched) : undefined
}

const countLine = computed(() => {
  const audience = audienceQuestions(c.value)
  const counts = props.campaign.combination_counts
  if (audience.length === 0 || !counts) return ''
  if (audience.some((q) => isOwnText(selection.value[q.id]))) return 'Counts appear after your answer has been read.'
  if (audience.some((q) => !selection.value[q.id] && q.code !== 'confirm_understanding')) return 'Recipients are shown when every audience question has an answer.'
  const row = countOf(c.value, counts.rows, selection.value)
  if (!row) return 'There is no count for this combination of answers.'
  const parts = c.value.channels.map((channel) => `${number(row[channel])} can receive ${channelWord[channel]}`)
  return `${join(parts)}. Counted at ${time(counts.counted_at)}.`
})

const tooLong = (q: Question) => {
  const choice = selection.value[q.id]
  return isOwnText(choice) ? Math.max(0, length(choice.text) - LIMITS.answer) : 0
}
const reason = computed(() => {
  const open = openQuestions(c.value, selection.value)
  const long = open.find((q) => tooLong(q) > 0)
  if (long) return `Remove ${count(tooLong(long), 'character')} from your answer`
  return open.length > 0 ? `${count(open.length, 'question')} left to answer` : ''
})

function writeOwn(q: Question) {
  selection.value[q.id] = { text: '' }
  void nextTick(() => document.getElementById(`own-${q.id}`)?.focus())
}
function explain() {
  const q = firstOpen(c.value, selection.value)
  if (!q) return
  const target = document.getElementById(`own-${q.id}`) ?? document.querySelector<HTMLElement>(`#q-${CSS.escape(q.id)} input`)
  target?.focus({ preventScroll: true })
  target?.closest('fieldset')?.scrollIntoView({ block: 'center' })
}

async function send() {
  busy.value = true
  error.value = null
  // Set before the answer, because the next round can arrive first.
  sent.value = true
  try {
    await props.act({ type: 'answer', submission: answersOf(c.value, selection.value) })
  } catch (e) {
    sent.value = false
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

const understood = computed(() => {
  const { conditions, channels, intent, offer } = c.value
  const open = c.value.questions.some((q) => q.kind === 'offer')
  return [
    ['Channels', join(channels.map((channel) => CHANNEL[channel]))],
    ['Offer', open || offer.status === 'unclear' ? 'Still open' : intent.offer.type === 'percent' ? `${intent.offer.value}% off` : 'No offer'],
    ['Tone', toneName(intent.tone)],
    ['Message language', languageName(intent.language)],
    ['Message goal', intent.message_goal],
    ...(conditions.length > 0 ? [] : [['Audience', 'Depends on your answers']]),
  ]
})

const viewingBrief = ref(false)
</script>

<template>
  <div class="frame">
    <div class="crumb">
      <RailButton /><AppIcon name="note" class="optional" /><span class="optional">New campaign</span
      ><AppIcon name="chevron" class="optional" /><b>{{ single ? 'One question' : 'Questions' }}</b>
      <span v-if="c.round > 1" class="round">Round {{ c.round }} of 3</span>
    </div>

    <section class="ask">
      <template v-if="!single">
        <h1 tabindex="-1">A few questions about your campaign</h1>
        <p class="about">Your answers decide who receives it and what it offers.</p>
      </template>
      <NoticeBox v-for="text in unsent" :key="text" class="gap" kind="neutral" title="The questions changed before your answer was sent">
        <p class="written">“{{ text }}”</p>
      </NoticeBox>

      <fieldset v-for="(q, i) in c.questions" :id="`q-${q.id}`" :key="`${c.id} ${q.id}`" :aria-describedby="`about-${q.id}`">
        <legend>
          <component :is="single ? 'h1' : 'h2'" :tabindex="single ? -1 : undefined">{{ questionText(q).heading }}</component>
        </legend>
        <p v-if="questionText(q).about" :id="`about-${q.id}`" class="about written">{{ questionText(q).about }}</p>
        <p v-if="i === 0 && isLastRound(c)" class="about">This is the last round, so please choose one of the answers.</p>
        <p v-if="i === 0 && c.conditions.length > 0 && !confirms" class="clear">
          <b>Already clear</b> <SentenceText :parts="conditionsText(c.conditions)" />
          <span v-if="assumed(c.assumptions)" class="assumption"><AppIcon name="info" />Assumes {{ assumed(c.assumptions) }}</span>
        </p>

        <dl v-if="q.code === 'confirm_understanding'" class="understood">
          <div v-if="c.conditions.length > 0">
            <dt>Audience</dt>
            <dd>
              <SentenceText :parts="conditionsText(c.conditions)" />
              <span v-if="assumed(c.assumptions)" class="assumption"><AppIcon name="info" />Assumes {{ assumed(c.assumptions) }}</span>
            </dd>
          </div>
          <div v-for="[name, value] in understood" :key="name">
            <dt>{{ name }}</dt>
            <dd class="written">{{ value }}</dd>
          </div>
        </dl>

        <div class="options">
          <AnswerCard
            v-for="o in q.options"
            :key="o.id"
            :type="isConfirmation(c, q) ? 'checkbox' : 'radio'"
            :name="q.id"
            :value="o.id"
            :checked="(selection[q.id] as { option?: string } | undefined)?.option === o.id"
            :text="optionText(q, o)"
            :reason="q.recommended?.option === o.id && q.code !== 'conditions_changed' ? q.recommended.reason : undefined"
            :assumption="assumed(o.assumptions)"
            :count="optionCount(q, o.id)"
            @choose="(checked) => (selection[q.id] = checked ? { option: o.id } : undefined)"
          />
          <AnswerCard
            v-if="ownTextAllowed(c, q)"
            type="radio"
            :name="q.id"
            value=""
            :checked="isOwnText(selection[q.id])"
            :text="{ label: 'Something else' }"
            @choose="writeOwn(q)"
          >
            <div v-if="isOwnText(selection[q.id])" class="own">
              <textarea
                :id="`own-${q.id}`"
                v-model="(selection[q.id] as { text: string }).text"
                class="field"
                rows="2"
                :readonly="busy"
                aria-label="Your answer"
                :aria-describedby="`size-${q.id}`"
              />
              <small :id="`size-${q.id}`" :class="{ over: tooLong(q) > 0 }"
                >{{ length((selection[q.id] as { text: string }).text) }} / {{ LIMITS.answer }} characters. The AI reads your answer first and may ask
                again.</small
              >
            </div>
          </AnswerCard>
        </div>
        <p v-if="q.kind === 'offer' && ownTextAllowed(c, q)" class="about">Another percentage? Choose “Something else”.</p>
      </fieldset>

      <NoticeBox v-if="error" class="gap" kind="problem" role="alert" :title="error.title" :detail="error.detail" />
      <div class="foot">
        <button type="button" class="button" @click="viewingBrief = true"><AppIcon name="note" />View brief</button>
        <div class="go">
          <span v-if="reason" id="reason">{{ reason }}</span>
          <MainButton :unavailable="reason !== ''" reason="reason" :busy @press="send" @explain="explain">
            {{ busy ? 'Sending…' : usesOwnText ? 'Send answers' : 'Review messages' }}<AppIcon name="arrow" />
          </MainButton>
        </div>
      </div>
      <p class="counts" role="status">{{ countLine }}</p>
    </section>
    <BriefDialog v-if="viewingBrief" :brief="campaign.brief" @close="viewingBrief = false" @reuse="emit('reuse')" />
  </div>
</template>

<style scoped>
.crumb {
  display: flex;
  align-items: center;
  gap: 9px;
  padding-top: clamp(16px, 2.8vh, 28px);
  font-size: 14px;
  font-weight: 600;
  color: var(--muted);
}
.crumb b {
  color: var(--ink);
}
.round {
  padding: 2px 9px;
  border-radius: 20px;
  background: #e5ede9;
  color: #33504a;
  font-size: 12.5px;
  white-space: nowrap;
}
.ask {
  max-width: 705px;
  margin: clamp(24px, 6vh, 80px) auto 40px;
}
h1 {
  font-size: clamp(28px, 2.6vw, 40px);
  line-height: 1.12;
  letter-spacing: -0.05em;
  overflow-wrap: anywhere;
}
h1:focus {
  outline: none;
}
h2 {
  font-size: 20px;
  overflow-wrap: anywhere;
}
.about {
  margin-top: 6px;
  color: var(--muted);
}
h1 + .about {
  margin-top: 10px;
  font-size: 16px;
}
h1 ~ fieldset {
  margin-top: 28px;
}
.gap {
  margin-top: 18px;
}
.clear {
  margin-top: 14px;
  padding: 9px 14px;
  border: 1px solid var(--summary-line);
  border-radius: 11px;
  background: #f4f8f6;
  font-size: 14px;
}
.clear b {
  margin-right: 8px;
  font-weight: 650;
  color: var(--muted);
}
.assumption {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-left: 10px;
  font-size: 13px;
  font-weight: 600;
}
.assumption svg {
  width: 15px;
}
.understood {
  margin-top: 14px;
  padding: 6px 18px;
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--surface);
}
.understood div {
  display: grid;
  grid-template-columns: 150px 1fr;
  gap: 2px 16px;
  padding: 9px 0;
}
.understood div + div {
  border-top: 1px solid var(--line);
}
.understood dt {
  color: var(--muted);
  font-size: 14px;
}
.understood dd {
  min-width: 0;
  font-weight: 600;
}
.options {
  display: grid;
  gap: 9px;
  margin-top: 14px;
}
.own {
  padding: 0 18px 14px 50px;
}
.own small {
  display: block;
  margin-top: 6px;
  color: var(--muted);
}
.own .over {
  color: var(--problem);
  font-weight: 650;
}
.foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 26px;
}
.go {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 12px;
}
#reason {
  font-size: 13px;
  font-weight: 650;
  color: var(--muted);
}
.counts {
  min-height: 20px;
  margin-top: 14px;
  font-size: 13px;
  color: var(--muted);
}
@media (max-width: 680px) {
  .optional {
    display: none;
  }
  .go {
    width: 100%;
  }
  .own {
    padding: 0 12px 12px;
  }
  .understood div {
    grid-template-columns: 1fr;
  }
}
</style>
