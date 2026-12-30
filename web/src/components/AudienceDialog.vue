<script setup lang="ts">
import { computed, onMounted, reactive, useTemplateRef } from 'vue'
import type { Assumption, Problem, Rule } from '../api/types'
import { audienceKey, toAudienceDraft, toRule } from '../logic/audience'
import { ruleText } from '../wording/rule'
import AppDialog from './AppDialog.vue'
import AudienceFields from './AudienceFields.vue'
import ConflictNotice from './ConflictNotice.vue'
import MainButton from './MainButton.vue'
import { useSaving } from './saving'
import SavingProblems from './SavingProblems.vue'
import SentenceText from './SentenceText.vue'

const props = defineProps<{
  title: string
  note: string
  button: string
  busyText: string
  rule: Rule
  assumptions: Assumption[]
  /** What the server found when this rule was sent before. */
  found?: Problem[]
  /** What somebody else saved. The marketer chooses between the two. */
  latest?: Rule
  /** Throws if the rule was not accepted. The dialog then keeps it. */
  save: (rule: Rule, changed: boolean) => Promise<void>
}>()
const emit = defineEmits<{ close: []; saved: [] }>()

// A copy from the moment of opening. A newer state never changes what is being edited.
const draft = reactive(toAudienceDraft(props.rule))
const before = JSON.stringify(draft)
const dirty = computed(() => JSON.stringify(draft) !== before)

const root = useTemplateRef<HTMLElement>('root')
const { busy, problems, other, failure, place, save: saving } = useSaving(root, (field) => audienceKey(field, draft))
onMounted(() => props.found && place(props.found))

async function submit() {
  const { rule, problems: found } = toRule(draft)
  if (await saving(found, () => props.save(rule, dirty.value))) emit('saved')
}
</script>

<template>
  <AppDialog :title :dirty :busy @close="emit('close')">
    <ConflictNotice v-if="latest"><SentenceText :parts="ruleText(latest)" /></ConflictNotice>
    <SavingProblems :failure :other />
    <div ref="root"><AudienceFields v-model="draft" v-model:problems="problems" :assumptions :busy /></div>
    <template #actions="{ close }">
      <small class="note">{{ latest ? '' : note }}</small>
      <button v-if="latest" type="button" class="button" @click="busy || emit('close')">Use the latest version</button>
      <button v-else type="button" class="button" @click="close">Cancel</button>
      <MainButton small :busy @press="submit">{{ busy ? busyText : latest ? 'Save my version' : button }}</MainButton>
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
