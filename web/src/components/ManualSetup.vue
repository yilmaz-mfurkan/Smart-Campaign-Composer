<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, useTemplateRef, watch } from 'vue'
import type { Intent, Rule } from '../api/types'
import { audienceKey, toAudienceDraft, toRule } from '../logic/audience'
import { detailsKey, toDetailsDraft, toIntent } from '../logic/details'
import AudienceFields from './AudienceFields.vue'
import DetailsFields from './DetailsFields.vue'
import MainButton from './MainButton.vue'
import { useSaving } from './saving'
import SavingProblems from './SavingProblems.vue'

const props = defineProps<{ save: (rule: Rule, intent: Intent) => Promise<void> }>()
const emit = defineEmits<{ back: []; /** Something is filled in that is not saved. */ unsaved: [unsaved: boolean] }>()

// Nothing is chosen in advance. The marketer decides about the offer, too.
const audience = reactive(toAudienceDraft(null))
const details = reactive(toDetailsDraft(null))

const content = () => JSON.stringify([audience, details])
const empty = content()
watch(computed(() => content() !== empty), (filled) => emit('unsaved', filled))
onBeforeUnmount(() => emit('unsaved', false))

const root = useTemplateRef<HTMLElement>('root')
const { busy, problems, other, failure, save: saving } = useSaving(root, (field) => audienceKey(field, audience) ?? detailsKey(field), false)

async function submit() {
  const { rule, problems: inRule } = toRule(audience)
  const { intent, problems: inIntent } = toIntent(details)
  await saving({ ...inRule, ...inIntent }, () => props.save(rule, intent!))
}
</script>

<template>
  <div ref="root" class="setup">
    <section>
      <h2>Audience</h2>
      <AudienceFields v-model="audience" v-model:problems="problems" :assumptions="[]" :busy />
    </section>
    <section>
      <h2>Message details</h2>
      <DetailsFields v-model="details" v-model:problems="problems" :busy />
    </section>
    <SavingProblems :failure :other />
    <div class="buttons">
      <button type="button" class="button" :aria-disabled="busy || undefined" @click="busy || emit('back')">Back</button>
      <MainButton :busy @press="submit">{{ busy ? 'Counting…' : 'Save and count' }}</MainButton>
    </div>
  </div>
</template>

<style scoped>
.setup {
  display: grid;
  gap: 16px;
  margin-top: 24px;
}
section {
  display: grid;
  gap: 14px;
  padding: 20px;
  border: 1px solid var(--line);
  border-radius: 14px;
  background: var(--surface);
}
h2 {
  font-size: 19px;
}
.buttons {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
</style>
