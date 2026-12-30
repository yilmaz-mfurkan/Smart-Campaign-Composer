<script setup lang="ts">
import { computed, reactive, useTemplateRef } from 'vue'
import type { Intent } from '../api/types'
import { detailsKey, toDetailsDraft, toIntent } from '../logic/details'
import AppDialog from './AppDialog.vue'
import DetailsFields from './DetailsFields.vue'
import MainButton from './MainButton.vue'
import { useSaving } from './saving'
import SavingProblems from './SavingProblems.vue'

const props = defineProps<{ intent: Intent; /** Throws if it was not saved. */ save: (intent: Intent) => Promise<void> }>()
const emit = defineEmits<{ close: [] }>()

const draft = reactive(toDetailsDraft(props.intent))
const before = JSON.stringify(draft)
const dirty = computed(() => JSON.stringify(draft) !== before)

const root = useTemplateRef<HTMLElement>('root')
const { busy, problems, other, failure, save: saving } = useSaving(root, detailsKey)

async function submit() {
  if (!dirty.value) return emit('close')
  const { intent, problems: found } = toIntent(draft)
  if (await saving(found, () => props.save(intent!))) emit('close')
}
</script>

<template>
  <AppDialog title="Edit details" :dirty :busy @close="emit('close')">
    <SavingProblems :failure :other />
    <div ref="root"><DetailsFields v-model="draft" v-model:problems="problems" :busy /></div>
    <template #actions="{ close }">
      <small class="note">Different details mark your messages as outdated.</small>
      <button type="button" class="button" @click="close">Cancel</button>
      <MainButton small :busy @press="submit">{{ busy ? 'Saving…' : 'Save changes' }}</MainButton>
    </template>
  </AppDialog>
</template>

<style scoped>
.note {
  flex: 1 1 170px;
  color: var(--muted);
  line-height: 1.4;
}
</style>
