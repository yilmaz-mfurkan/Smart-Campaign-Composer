<script setup lang="ts">
import { computed, nextTick, useId, useTemplateRef } from 'vue'
import type { FieldProblems } from '../logic/audience'
import type { DetailsDraft } from '../logic/details'
import { length, LIMITS } from '../logic/text'
import { LANGUAGE, TONE } from '../wording/names'
import FieldProblem from './FieldProblem.vue'

defineProps<{ busy: boolean }>()
const draft = defineModel<DetailsDraft>({ required: true })
const problems = defineModel<FieldProblems>('problems', { required: true })

const id = useId()
const percent = useTemplateRef<HTMLInputElement>('percent')
function clear(...keys: string[]) {
  for (const key of keys) delete problems.value[`intent.${key}`]
}
const invalid = (key: string) => (problems.value[`intent.${key}`] ? true : undefined)
async function offerChanged() {
  clear('offer', 'offer.value', 'offer.type')
  await nextTick()
  percent.value?.focus()
}
/** With a value this page does not know, so it never changes silently. */
const withCurrent = (names: Record<string, string>, current: string) =>
  Object.entries(current && !Object.hasOwn(names, current) ? { ...names, [current]: current } : names)
const tones = computed(() => withCurrent(TONE, draft.value.tone))
const languages = computed(() => withCurrent(LANGUAGE, draft.value.language))
</script>

<template>
  <fieldset class="details" :disabled="busy">
    <legend class="sr">Message details</legend>
    <fieldset>
      <legend class="name">Offer</legend>
      <div class="offer">
        <label v-for="[value, text] in [['none', 'No offer'], ['percent', 'Percentage']] as const" :key="value">
          <input v-model="draft.offer" type="radio" :name="`${id}-offer`" :value :aria-invalid="invalid('offer')" @change="offerChanged" />{{ text }}
        </label>
        <label v-if="draft.offer === 'percent'" class="percent">
          <input
            ref="percent"
            v-model="draft.percent"
            class="field"
            inputmode="numeric"
            autocomplete="off"
            aria-label="Percentage"
            :aria-invalid="invalid('offer.value')"
            :aria-describedby="`${id}-offer-problem`"
            @input="clear('offer.value')"
          />% off
        </label>
      </div>
      <div :id="`${id}-offer-problem`">
        <FieldProblem v-for="key in ['intent.offer', 'intent.offer.type', 'intent.offer.value']" :key :field="key" :problem="problems[key]" />
      </div>
    </fieldset>

    <div class="two">
      <div>
        <label class="name" :for="`${id}-tone`">Tone</label>
        <select :id="`${id}-tone`" v-model="draft.tone" class="field" :aria-invalid="invalid('tone')" :aria-describedby="`${id}-tone-problem`" @change="clear('tone')">
          <option v-if="draft.tone === ''" value="" disabled>Choose…</option>
          <option v-for="[value, text] in tones" :key="value" :value>{{ text }}</option>
        </select>
        <div :id="`${id}-tone-problem`"><FieldProblem field="intent.tone" :problem="problems['intent.tone']" /></div>
      </div>
      <div>
        <label class="name" :for="`${id}-language`">Message language</label>
        <select
          :id="`${id}-language`"
          v-model="draft.language"
          class="field"
          :aria-invalid="invalid('language')"
          :aria-describedby="`${id}-language-problem`"
          @change="clear('language')"
        >
          <option v-if="draft.language === ''" value="" disabled>Choose…</option>
          <option v-for="[value, text] in languages" :key="value" :value>{{ text }}</option>
        </select>
        <div :id="`${id}-language-problem`"><FieldProblem field="intent.language" :problem="problems['intent.language']" /></div>
      </div>
    </div>

    <div>
      <label class="name" :for="`${id}-goal`">Message goal</label>
      <textarea
        :id="`${id}-goal`"
        v-model="draft.goal"
        class="field"
        rows="3"
        :aria-invalid="invalid('message_goal')"
        :aria-describedby="`${id}-goal-problem ${id}-goal-help`"
        @input="clear('message_goal')"
      />
      <div :id="`${id}-goal-problem`"><FieldProblem field="intent.message_goal" :problem="problems['intent.message_goal']" /></div>
      <p :id="`${id}-goal-help`" class="help">
        <span>What the messages should say. It is also the campaign title.</span><span>{{ length(draft.goal) }} / {{ LIMITS.goal }}</span>
      </p>
    </div>
  </fieldset>
</template>

<style scoped>
.details {
  display: grid;
  gap: 16px;
}
.name {
  display: block;
  margin-bottom: 6px;
  font-weight: 650;
}
.offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 20px;
  min-height: 40px;
}
.offer label {
  display: flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
}
.offer input[type='radio'] {
  width: 18px;
  height: 18px;
  margin: 0;
  accent-color: var(--primary);
}
.percent .field {
  width: 70px;
  padding: 6px 10px;
}
.two {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(190px, 100%), 1fr));
  gap: 14px;
}
.field[aria-invalid='true'] {
  border-color: var(--problem);
  box-shadow: 0 0 0 1px var(--problem);
}
[id$='-problem'] > * {
  margin-top: 7px;
}
.help {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  margin-top: 6px;
  font-size: 13px;
  color: var(--muted);
}
.help span:last-child {
  white-space: nowrap;
}
</style>
