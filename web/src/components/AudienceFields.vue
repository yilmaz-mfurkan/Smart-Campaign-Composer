<script setup lang="ts">
import { nextTick, ref, useId, useTemplateRef } from 'vue'
import type { Assumption } from '../api/types'
import { parseAmount } from '../logic/amount'
import { addCondition, isAssumed, unusedTypes, usesDays, type AudienceDraft, type ConditionDraft, type FieldProblems } from '../logic/audience'
import { findProvince, PROVINCES } from '../logic/cities'
import { CONDITION } from '../wording/names'
import { amount } from '../wording/rule'
import AppIcon from './AppIcon.vue'
import FieldProblem from './FieldProblem.vue'

defineProps<{ assumptions: Assumption[]; busy: boolean }>()
const draft = defineModel<AudienceDraft>({ required: true })
const problems = defineModel<FieldProblems>('problems', { required: true })

const root = useTemplateRef<HTMLElement>('root')
const id = useId()
const nameOf = (type: string) => CONDITION[type] ?? `Another condition (${type})`

const mine = (c: ConditionDraft) => Object.entries(problems.value).filter(([key]) => key === c.type || key.startsWith(`${c.type}.`))
function clear(...keys: string[]) {
  for (const key of keys) delete problems.value[key]
}
const invalid = (key: string) => (problems.value[key] ? true : undefined)

async function focus(selector: string) {
  await nextTick()
  root.value?.querySelector<HTMLElement>(selector)?.focus()
}

const choosing = ref(false)
async function chooseType() {
  choosing.value = !choosing.value
  if (choosing.value) await focus('.types button')
}
async function add(type: string) {
  addCondition(draft.value, type)
  choosing.value = false
  clear('conditions')
  await focus(`[data-type="${type}"] input`)
}
async function remove(c: ConditionDraft, index: number) {
  clear(...mine(c).map(([key]) => key))
  draft.value.conditions.splice(index, 1)
  const next = Math.min(index, draft.value.conditions.length - 1)
  await focus(next < 0 ? '.add' : `.condition:nth-child(${next + 1}) .remove`)
}

function addCity(c: ConditionDraft) {
  if (!c.city.trim()) return
  const city = findProvince(c.city)
  if (!city) {
    problems.value['city.in'] = { code: 'unknown_city', meta: { value: c.city.trim() } }
    return
  }
  if (!c.in.includes(city)) c.in.push(city)
  c.city = ''
  clear('city.in')
}
async function removeCity(c: ConditionDraft, index: number) {
  c.in.splice(index, 1)
  await focus('.city-field')
}

function readAs(text: string): string {
  const value = parseAmount(text)
  return typeof value === 'number' ? `${amount(value)} TL` : ''
}
</script>

<template>
  <fieldset ref="root" class="audience" :disabled="busy">
    <legend class="sr">Who should receive this?</legend>
    <div class="scope">
      <label v-for="[value, text] in [['SEGMENT', 'Customers who match all of these'], ['ALL_CUSTOMERS', 'All customers']] as const" :key="value">
        <input v-model="draft.scope" type="radio" :name="`${id}-scope`" :value />{{ text }}
      </label>
    </div>

    <p v-if="draft.scope === 'ALL_CUSTOMERS'" class="everyone">
      Everyone matches, without any condition. Only customers who agreed to SMS or email receive a message. You confirm the large audience before you
      approve.
    </p>
    <template v-else>
      <div v-if="draft.conditions.length > 0" class="conditions">
        <div v-for="(c, i) in draft.conditions" :key="c.type" class="condition" role="group" :aria-label="nameOf(c.type)" :data-type="c.type">
          <div class="top">
            <h3>{{ nameOf(c.type) }}</h3>
            <label v-if="usesDays(c.type)" class="days">
              in the last
              <input
                v-model="c.days"
                class="field"
                inputmode="numeric"
                autocomplete="off"
                :aria-label="`${nameOf(c.type)} in the last, days`"
                :aria-invalid="invalid(`${c.type}.within_days`)"
                :aria-describedby="`${id}-${c.type}`"
                @input="clear(`${c.type}.within_days`)"
              />
              days
            </label>
            <button type="button" class="remove" :aria-label="`Remove ${nameOf(c.type)}`" @click="remove(c, i)"><AppIcon name="close" /></button>
          </div>

          <div v-if="c.type === 'city'" class="cities">
            <span v-for="(name, k) in c.in" :key="name" class="chip"
              >{{ name }}<button type="button" :aria-label="`Remove ${name}`" @click="removeCity(c, k)"><AppIcon name="close" /></button
            ></span>
            <span class="add-city">
              <input
                v-model="c.city"
                class="field city-field"
                :list="`${id}-provinces`"
                placeholder="Add a city"
                aria-label="Add a city"
                autocomplete="off"
                :aria-invalid="invalid('city.in')"
                :aria-describedby="`${id}-${c.type}`"
                @input="clear('city.in')"
                @keydown.enter.prevent="addCity(c)"
              />
              <button type="button" class="button" @click="addCity(c)">Add</button>
            </span>
            <datalist :id="`${id}-provinces`"><option v-for="p in PROVINCES" :key="p" :value="p" /></datalist>
          </div>

          <div v-if="c.type === 'total_spent'" class="money">
            <label v-for="[side, text] in [['min', 'At least'], ['max', 'At most']] as const" :key="side">
              {{ text }}
              <span>
                <input
                  v-model="c[side]"
                  class="field"
                  inputmode="decimal"
                  autocomplete="off"
                  :aria-invalid="invalid(`total_spent.${side}`)"
                  :aria-describedby="`${id}-${side} ${id}-${c.type}`"
                  @input="clear('total_spent.min', 'total_spent.max')"
                />TL
              </span>
              <small :id="`${id}-${side}`">{{ readAs(c[side]) }}</small>
            </label>
          </div>

          <div :id="`${id}-${c.type}`" class="below">
            <FieldProblem v-for="[key, p] in mine(c)" :key :field="key" :problem="p" />
            <small v-if="isAssumed(c, assumptions)" class="assumed">Assumed, not exactly in your brief</small>
          </div>
        </div>
      </div>
      <FieldProblem field="conditions" :problem="problems.conditions" alone />

      <div v-if="unusedTypes(draft).length > 0">
        <button type="button" class="button add" :aria-expanded="choosing" @click="chooseType"><AppIcon name="plus" />Add a condition</button>
        <div v-if="choosing" class="types">
          <button v-for="type in unusedTypes(draft)" :key="type" type="button" class="button" @click="add(type)">{{ nameOf(type) }}</button>
        </div>
      </div>
    </template>
  </fieldset>
</template>

<style scoped>
.audience {
  display: grid;
  gap: 14px;
}
.scope {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 22px;
}
.scope label {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  font-weight: 650;
  cursor: pointer;
}
.scope input {
  width: 18px;
  height: 18px;
  margin: 0;
  accent-color: var(--primary);
}
.everyone {
  padding: 13px 15px;
  border-radius: 11px;
  background: var(--warning-bg);
  color: var(--warning);
  font-size: 14px;
}
.conditions {
  display: grid;
  gap: 9px;
}
.condition {
  padding: 11px 12px 11px 15px;
  border: 1px solid var(--line);
  border-radius: 11px;
  background: var(--bg);
}
.top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
}
h3 {
  flex: 1 1 130px;
  font-size: 14.5px;
  letter-spacing: -0.01em;
}
.days {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  color: var(--muted);
}
.days .field {
  width: 74px;
  padding: 6px 9px;
  color: var(--ink);
}
.remove,
.chip button {
  display: grid;
  place-items: center;
  padding: 0;
  border: 0;
  border-radius: 7px;
  background: none;
  color: var(--muted);
}
.remove {
  width: 30px;
  height: 30px;
}
.remove:hover,
.chip button:hover {
  background: #dfe8e3;
  color: var(--ink);
}
.remove svg {
  width: 17px;
}
.cities {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 9px;
}
.chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 4px 3px 11px;
  border: 1px solid var(--summary-line);
  border-radius: 20px;
  background: var(--summary);
  font-size: 14px;
  font-weight: 600;
}
.chip button {
  width: 26px;
  height: 26px;
  border-radius: 50%;
}
.chip svg {
  width: 13px;
}
.add-city {
  display: flex;
  flex: 1 1 200px;
  gap: 6px;
}
.add-city .field {
  min-width: 0;
  padding: 6px 11px;
}
.money {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
  margin-top: 8px;
}
.money label {
  font-size: 13.5px;
  color: var(--muted);
}
.money span {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-top: 4px;
}
.money .field {
  min-width: 0;
  padding: 7px 10px;
  color: var(--ink);
}
.money small {
  display: block;
  min-height: 20px;
  margin-top: 3px;
}
.field[aria-invalid='true'] {
  border-color: var(--problem);
  box-shadow: 0 0 0 1px var(--problem);
}
.below:not(:empty) {
  display: grid;
  justify-items: start;
  gap: 6px;
}
.below > * {
  margin-top: 8px;
}
.assumed {
  padding: 2px 8px;
  border-radius: 5px;
  background: #ffebaf;
  color: #574008;
  font-weight: 650;
  font-size: 12px;
}
.types {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 9px;
}
@media (max-width: 680px) {
  .top {
    position: relative;
    padding-right: 34px;
  }
  .remove {
    position: absolute;
    top: -4px;
    right: -4px;
  }
}
</style>
