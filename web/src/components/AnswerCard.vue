<script setup lang="ts">
import type { OptionText } from '../wording/questions'
import AppIcon from './AppIcon.vue'
import SentenceText from './SentenceText.vue'

defineProps<{
  type: 'radio' | 'checkbox'
  name: string
  value: string
  checked: boolean
  text: OptionText
  /** Set only for the option that the API recommends. */
  reason?: string
  assumption?: string
  count?: string
}>()
const emit = defineEmits<{ choose: [checked: boolean] }>()
</script>

<template>
  <div class="card" :class="{ checked }">
    <label>
      <input :type :name :value :checked @change="emit('choose', ($event.target as HTMLInputElement).checked)" />
      <span class="text">
        <strong>{{ text.label }}</strong>
        <em v-if="reason !== undefined" class="tag recommended">Recommended</em>
        <em v-if="text.tag" class="tag">{{ text.tag }}</em>
        <span v-if="text.sentence" class="sentence"><SentenceText :parts="text.sentence" /></span>
        <small v-if="reason">{{ reason }}</small>
        <small v-if="text.detail">{{ text.detail }}</small>
        <small v-if="assumption" class="assumption"><AppIcon name="info" />Assumes {{ assumption }}</small>
      </span>
      <span v-if="count" class="count">{{ count }} <small>customers</small></span>
    </label>
    <slot />
  </div>
</template>

<style scoped>
.card {
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--surface);
  transition: background 0.16s, border-color 0.16s;
}
.card:hover {
  border-color: #9dbcae;
}
.checked,
.checked:hover {
  background: var(--selected);
  border-color: var(--primary);
  box-shadow: inset 0 0 0 1px var(--primary);
}
.card:has(input:focus-visible) {
  outline: 3px solid var(--focus);
  outline-offset: 3px;
}
label {
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 14px;
  padding: 14px 18px;
  cursor: pointer;
}
input {
  width: 18px;
  height: 18px;
  margin: 0;
  accent-color: var(--primary);
}
input:focus-visible {
  outline: none;
}
.text {
  min-width: 0;
  overflow-wrap: anywhere;
}
.text > strong {
  font-size: 16px;
  font-weight: 680;
}
.text small,
.sentence {
  display: block;
  margin-top: 3px;
  line-height: 1.45;
}
.text small {
  font-size: 14px;
  color: var(--muted);
}
.text .assumption {
  display: flex;
  align-items: center;
  gap: 6px;
  color: var(--ink);
  font-weight: 600;
}
.assumption svg {
  width: 15px;
}
.tag {
  display: inline-block;
  margin-left: 7px;
  padding: 2px 7px;
  border-radius: 5px;
  background: #e5ede9;
  color: #33504a;
  font-size: 12px;
  font-style: normal;
  font-weight: 650;
}
.recommended {
  background: #ffebaf;
  color: #574008;
}
.count {
  text-align: right;
  font-size: 21px;
  font-weight: 700;
  line-height: 1.15;
  letter-spacing: -0.03em;
  white-space: nowrap;
}
.count small {
  display: block;
  margin-top: 3px;
  font-weight: 450;
  letter-spacing: 0;
}
@media (max-width: 680px) {
  label {
    grid-template-columns: auto 1fr;
    gap: 4px 11px;
    padding: 13px 12px;
  }
  .count {
    grid-column: 2;
    text-align: left;
    font-size: 15px;
  }
  .count small {
    display: inline;
  }
}
</style>
