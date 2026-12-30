<script setup lang="ts">
import { computed, reactive, useTemplateRef } from 'vue'
import type { Intent } from '../api/types'
import { detailsKey, toDetailsDraft, toIntent } from '../logic/details'
import { detailsText } from '../wording/names'
import AppDialog from './AppDialog.vue'
import ConflictNotice from './ConflictNotice.vue'
import DetailsFields from './DetailsFields.vue'
import MainButton from './MainButton.vue'
import { useSaving } from './saving'
import SavingProblems from './SavingProblems.vue'

const props = defineProps<{
  intent: Intent
  /** What somebody else saved. The marketer chooses between the two. */
  latest?: Intent
  /** Throws if it was not saved. */
  save: (intent: Intent) => Promise<void>
}>()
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
    <ConflictNotice v-if="latest"
      >{{ detailsText(latest) }}<br /><span class="written">{{ latest.message_goal }}</span></ConflictNotice
    >
    <SavingProblems :failure :other />
    <div ref="root"><DetailsFields v-model="draft" v-model:problems="problems" :busy /></div>
    <template #actions="{ close }">
      <small class="note">{{ latest ? '' : 'Different details mark your messages as outdated.' }}</small>
      <button v-if="latest" type="button" class="button" @click="busy || emit('close')">Use the latest version</button>
      <button v-else type="button" class="button" @click="close">Cancel</button>
      <MainButton small :busy @press="submit">{{ busy ? 'Saving…' : latest ? 'Save my version' : 'Save changes' }}</MainButton>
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
