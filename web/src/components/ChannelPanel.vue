<script setup lang="ts">
import { computed } from 'vue'
import type { ChannelState, Length, Message, Problem, Warning } from '../api/types'
import { LIMITS } from '../logic/text'
import { count, number } from '../wording/format'
import { CHANNEL, channelWord } from '../wording/names'
import { blockerText, FIX, generationErrorText, warningText, type ErrorText, type Fix, type ProblemText } from '../wording/problems'
import AppIcon from './AppIcon.vue'
import NoticeBox, { type NoticeKind } from './NoticeBox.vue'
import ToggleSwitch from './ToggleSwitch.vue'

const props = defineProps<{
  state: ChannelState
  /** Only those of this channel. */
  blockers: Problem[]
  warnings: Warning[]
  lengths: Length[]
  /** Which of the invented customers is shown. */
  person: number
  language: string | undefined
  /** AI would replace the text. The marketer has to agree first. */
  asking: 'write' | 'shorten' | null
  error: ErrorText | null
  busy: boolean
}>()
const emit = defineEmits<{ toggle: []; fix: [Fix['do']]; keep: []; replace: [] }>()

const channel = computed(() => props.state.channel)
const name = computed(() => channelWord[channel.value])
const generating = computed(() => props.state.status === 'generating')
const hasText = computed(() => props.state.message !== null)
const message = computed<Message | null>(() => props.state.previews[props.person]?.message ?? props.state.message)

/** The part of this example that is over the limit. The notice decides, not this. */
const smsParts = computed(() => {
  const characters = [...(message.value?.body ?? '').normalize('NFC')]
  return [characters.slice(0, LIMITS.sms).join(''), characters.slice(LIMITS.sms).join('')]
})

interface Notice extends ProblemText {
  key: string
  kind: NoticeKind
}

const notices = computed<Notice[]>(() => {
  const s = props.state
  if (generating.value) {
    const detail = hasText.value ? 'Your current text stays until the new one is ready.' : 'You can leave this page. Writing continues.'
    return [{ key: 'writing', kind: 'neutral', title: `Writing ${name.value}…`, detail, fixes: [] }]
  }
  const list: Notice[] = []
  let problems = props.blockers
  if (!hasText.value && (s.status === 'failed' || s.status === 'incomplete')) {
    // These say why the text is missing, so the missing text is not a notice of its own.
    problems = problems.filter((b) => b.code !== 'content_missing')
    list.push(
      s.status === 'failed'
        ? { key: 'failed', kind: 'problem', title: `The ${name.value} could not be written`, detail: s.error ? generationErrorText(s.error, s.channel) : 'Something went wrong.', fixes: [FIX.tryAgain, FIX.writeMyself] }
        : { key: 'incomplete', kind: 'problem', title: 'Writing was interrupted', detail: 'The unfinished text was not saved.', fixes: [FIX.write, FIX.writeMyself] },
    )
  } else if (!hasText.value) {
    // An email has two missing parts, and one text brings both.
    const missing = problems.filter((b) => b.code === 'content_missing')
    if (missing.length > 1) {
      problems = problems.filter((b) => b.code !== 'content_missing')
      list.push({ ...blockerText({ code: 'content_missing', field: s.channel }), key: 'missing', kind: 'problem' })
    }
  }
  for (const b of problems) list.push({ ...blockerText(b), key: `${b.code} ${b.field}`, kind: 'problem' })
  const outdated = problems.some((b) => b.code === 'content_stale')
  if (hasText.value && s.error)
    list.push({
      key: 'error',
      kind: 'warning',
      title: 'Could not write a new version',
      detail: `${generationErrorText(s.error, s.channel)} Your previous text is unchanged.`,
      fixes: outdated ? [] : [FIX.tryAgain], // "Write again" is already offered
    })
  for (const w of props.warnings)
    list.push({ ...warningText(w), key: `${w.code} ${w.field}`, kind: w.code === 'channel_without_recipients' ? 'neutral' : 'warning' })
  const measured = props.lengths.find((l) => l.field === (s.channel === 'sms' ? 'sms.body' : 'email.subject'))
  if (list.length === 0 && measured)
    list.push({
      key: 'good',
      kind: 'good',
      title: `Fits all ${count(s.recipients, 'recipient')}`,
      detail: `Longest ${s.channel === 'sms' ? 'SMS' : 'subject'} is ${number(measured.longest)} of ${number(measured.limit)} characters.`,
      fixes: [],
    })
  return list
})

const offersWriting = computed(() => notices.value.some((n) => n.fixes.some((f) => f.do === 'write')))
</script>

<template>
  <section class="channel" :class="channel" :aria-label="CHANNEL[channel]">
    <header>
      <span class="tile"><AppIcon :name="channel" /></span>
      <div class="name">
        <h2>{{ CHANNEL[channel] }}</h2>
        <small>{{ state.selected ? count(state.recipients, 'recipient') : 'Not included' }}</small>
      </div>
      <template v-if="state.selected && hasText && !generating">
        <button v-if="!offersWriting && !asking" type="button" class="button quiet again" :aria-label="`Write ${name} again`" @click="emit('fix', 'write')">
          <AppIcon name="spark" /><span>Write again</span>
        </button>
        <button type="button" class="button quiet" :aria-label="`Edit ${name}`" @click="emit('fix', 'edit')"><AppIcon name="edit" /><span>Edit</span></button>
      </template>
      <ToggleSwitch :on="state.selected" :label="`Include ${name}`" :busy @toggle="emit('toggle')" />
    </header>

    <div v-if="!state.selected" class="empty">
      <AppIcon :name="channel" />
      <b>{{ CHANNEL[channel] }} is off</b>
      <p>{{ hasText ? 'Your text is saved. ' : '' }}Turn this channel on to include it.</p>
    </div>

    <template v-else>
      <div v-if="!message && !generating" class="empty"><AppIcon :name="channel" /><b>No {{ name }} text yet</b></div>
      <div v-else-if="channel === 'sms'" class="preview phone" :aria-busy="generating">
        <span class="sender"><AppIcon name="shop" /></span><strong>Your brand</strong>
        <p v-if="message" class="bubble written" :lang="language">{{ smsParts[0] }}<mark v-if="smsParts[1]">{{ smsParts[1] }}</mark></p>
        <div v-else class="bubble lines" aria-hidden="true"><i /><i /><i /></div>
      </div>
      <div v-else class="preview inbox" :aria-busy="generating">
        <div class="row">
          <span class="sender"><AppIcon name="shop" /></span>
          <span><strong>Your brand</strong><small>to me</small></span>
        </div>
        <template v-if="message">
          <p class="subject written" :lang="language">{{ message.subject }}</p>
          <p class="letter written" :lang="language">{{ message.body }}</p>
        </template>
        <div v-else class="lines" aria-hidden="true"><i /><i /><i /></div>
      </div>

      <div :id="`notices-${channel}`" class="notices">
        <NoticeBox
          v-if="asking"
          kind="warning"
          :title="`Replace the current ${name}?`"
          :detail="
            channel === 'email' && asking === 'shorten'
              ? 'Shortening writes a new subject and a new message. Both replace the current ones, with every edit you made.'
              : 'A new version replaces the current text, with every edit you made.'
          "
        >
          <template #actions>
            <button :id="`keep-${channel}`" type="button" class="button" @click="emit('keep')">Keep my text</button>
            <button type="button" class="button" :aria-disabled="busy || undefined" @click="busy || emit('replace')">
              <AppIcon name="spark" />{{ asking === 'shorten' ? 'Write a shorter version' : 'Write a new version' }}
            </button>
          </template>
        </NoticeBox>
        <NoticeBox v-if="error" kind="problem" role="alert" :title="error.title" :detail="error.detail" />
        <NoticeBox v-for="n in notices" :key="n.key" :kind="n.kind" :title="n.title" :detail="n.detail">
          <!-- While the question is open, the problems stay and only their buttons go. -->
          <template v-if="n.fixes.length > 0 && !asking" #actions>
            <button v-for="f in n.fixes" :key="f.label" type="button" class="button" :aria-disabled="busy || undefined" @click="busy || emit('fix', f.do)">
              <AppIcon :name="f.icon" />{{ f.label }}
            </button>
          </template>
        </NoticeBox>
      </div>
    </template>
  </section>
</template>

<style scoped>
.channel {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  padding: var(--pad);
}
header {
  display: flex;
  align-items: center;
  gap: 8px;
}
.tile {
  display: grid;
  place-items: center;
  flex: none;
  width: 38px;
  height: 38px;
  border-radius: 11px;
  background: #e5f3eb;
  color: #11644d;
}
.email .tile {
  background: #e4f0f0;
  color: #226068;
}
.tile svg {
  width: 22px;
  height: 22px;
}
.name {
  flex: 1;
  min-width: 0;
}
h2 {
  font-size: 19px;
}
small {
  display: block;
  color: var(--muted);
}
.empty {
  flex: 1;
  display: grid;
  place-content: center;
  justify-items: center;
  gap: 8px;
  min-height: 130px;
  padding: 22px;
  border-radius: 12px;
  background: var(--bg);
  text-align: center;
}
.empty p {
  font-size: 14px;
  color: var(--muted);
}
.preview {
  flex: 1;
  border: 1px solid var(--line);
  border-radius: 12px;
}
.sender {
  display: grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  background: #e4f0ea;
  color: #11644d;
}
.phone {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 18px;
  border-color: #e9efed;
  background: #f1f5f3;
}
.phone .sender {
  background: #dcebe4;
}
.bubble {
  max-width: 410px;
  margin-top: 6px;
  padding: 14px 17px;
  border-radius: 18px 18px 18px 4px;
  background: var(--surface);
  box-shadow: 0 1px 3px #0c332b14;
  line-height: 1.55;
}
mark {
  padding: 0 2px;
  border-radius: 3px;
  background: #ffe3e6;
  color: #962435;
}
.inbox {
  display: flex;
  flex-direction: column;
  gap: 11px;
  padding: 14px 18px 16px;
}
.inbox strong {
  font-size: 14px;
}
.subject {
  padding-top: 11px;
  border-top: 1px solid var(--line);
  font-size: 17px;
  font-weight: 700;
  line-height: 1.35;
  letter-spacing: -0.018em;
}
.letter {
  line-height: 1.5;
}
.lines {
  display: grid;
  gap: 9px;
  width: min(340px, 100%);
}
.lines i {
  height: 9px;
  border-radius: 5px;
  background: #dce7e1;
  animation: quiet 1.6s ease-in-out infinite;
}
.lines i:last-child {
  width: 58%;
}
@keyframes quiet {
  50% {
    opacity: 0.5;
  }
}
.notices {
  display: grid;
  gap: 8px;
}
.again svg {
  color: var(--primary);
}
@media (max-width: 1340px) {
  .quiet {
    padding-inline: 5px;
    gap: 5px;
    font-size: 13.5px;
  }
}
@media (min-width: 1051px) and (max-width: 1199px), (max-width: 460px) {
  .quiet {
    min-width: 34px;
  }
  .quiet span {
    display: none;
  }
}
</style>
