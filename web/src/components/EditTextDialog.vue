<script setup lang="ts">
import { computed, nextTick, reactive, ref, useTemplateRef } from 'vue'
import { isConflict } from '../api/error'
import type { Channel, Message } from '../api/types'
import { length, LIMITS } from '../logic/text'
import { number } from '../wording/format'
import { channelWord } from '../wording/names'
import { errorText, type ErrorText } from '../wording/problems'
import AppDialog from './AppDialog.vue'
import ConflictNotice from './ConflictNotice.vue'
import MainButton from './MainButton.vue'
import NoticeBox from './NoticeBox.vue'

const props = defineProps<{
  channel: Channel
  message: Message | null
  language: string | undefined
  /** What somebody else saved, or null for no text. The marketer chooses between the two. */
  latest?: Message | null
  /** Throws if the text was not saved. The dialog then keeps it. */
  save: (message: Message) => Promise<void>
}>()
const emit = defineEmits<{ close: [] }>()

// A copy from the moment of opening. A newer state never changes what is being edited.
const before = { subject: props.message?.subject ?? '', body: props.message?.body ?? '' }
const text = reactive({ ...before })
const dirty = computed(() => text.subject !== before.subject || text.body !== before.body)

const VARIABLES = [['first_name', 'First name'], ['last_name', 'Last name'], ['city', 'City']] as const
const fields = { subject: useTemplateRef<HTMLInputElement>('subject'), body: useTemplateRef<HTMLTextAreaElement>('body') }
const last = ref<'subject' | 'body'>('body')
async function insert(variable: string) {
  const field = fields[last.value].value
  if (!field || busy.value) return
  const start = field.selectionStart ?? field.value.length
  const inserted = `{{${variable}}}`
  text[last.value] = field.value.slice(0, start) + inserted + field.value.slice(field.selectionEnd ?? start)
  await nextTick()
  field.focus()
  field.setSelectionRange(start + inserted.length, start + inserted.length)
}

const busy = ref(false)
const error = ref<ErrorText | null>(null)
async function submit() {
  if (busy.value) return
  if (!dirty.value) return emit('close')
  busy.value = true
  error.value = null
  try {
    await props.save(props.channel === 'email' ? { ...text } : { body: text.body })
    emit('close')
  } catch (e) {
    if (!isConflict(e)) error.value = errorText(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog :title="`Edit ${channelWord[channel]}`" :dirty :busy @close="emit('close')">
    <ConflictNotice v-if="latest !== undefined">
      <template v-if="latest">
        <strong v-if="latest.subject" class="written" :lang="language">{{ latest.subject }}</strong>
        <span class="written" :lang="language">{{ latest.body }}</span>
      </template>
      <span v-else>No text</span>
    </ConflictNotice>
    <NoticeBox v-if="error" kind="problem" role="alert" :title="error.title" :detail="`${error.detail} Your text is still here.`" />
    <div v-if="channel === 'email'">
      <label for="edit-subject">Subject</label>
      <input
        id="edit-subject"
        ref="subject"
        v-model="text.subject"
        class="field"
        :lang="language"
        :readonly="busy"
        aria-describedby="subject-size"
        @focus="last = 'subject'"
        @keydown.enter.prevent="submit"
      />
      <small id="subject-size">{{ length(text.subject) }} / {{ LIMITS.subject }} as written</small>
    </div>
    <div>
      <label for="edit-body">Message</label>
      <textarea
        id="edit-body"
        ref="body"
        v-model="text.body"
        class="field"
        :lang="language"
        :rows="channel === 'sms' ? 5 : 10"
        :readonly="busy"
        aria-describedby="body-size"
        @focus="last = 'body'"
      />
      <div class="under">
        <span class="row wrap">
          Insert
          <button v-for="[variable, name] in VARIABLES" :key="variable" type="button" class="button" @click="insert(variable)">{{ name }}</button>
        </span>
        <small id="body-size">{{ number(length(text.body)) }} / {{ number(LIMITS[channel]) }} as written</small>
      </div>
    </div>
    <p class="muted">Names can make a message longer. The longest version is checked after saving.</p>
    <template #actions="{ close }">
      <button v-if="latest !== undefined" type="button" class="button" @click="busy || emit('close')">Use the latest version</button>
      <button v-else type="button" class="button" @click="close">Cancel</button>
      <MainButton small :busy @press="submit">{{ busy ? 'Saving…' : latest !== undefined ? 'Save my version' : 'Save changes' }}</MainButton>
    </template>
  </AppDialog>
</template>

<style scoped>
label {
  display: block;
  margin-bottom: 6px;
  font-weight: 650;
}
small {
  display: block;
  margin-top: 6px;
  text-align: right;
  white-space: nowrap;
  color: var(--muted);
}
.under {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 4px 12px;
  margin-top: 8px;
  font-size: 13px;
  color: var(--muted);
}
.under .button {
  min-height: 30px;
  padding: 3px 9px;
  font-size: 12.5px;
}
p {
  font-size: 13px;
}
</style>
