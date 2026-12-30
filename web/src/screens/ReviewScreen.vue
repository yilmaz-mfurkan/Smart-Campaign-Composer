<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { isConflict } from '../api/error'
import type { Act, Action, Campaign, Channel, ChannelState, Intent, Message, Problem, Rule } from '../api/types'
import AppIcon from '../components/AppIcon.vue'
import ApprovalBar from '../components/ApprovalBar.vue'
import AudienceDialog from '../components/AudienceDialog.vue'
import AudienceSummary from '../components/AudienceSummary.vue'
import BriefDialog from '../components/BriefDialog.vue'
import ChannelPanel from '../components/ChannelPanel.vue'
import DetailsDialog from '../components/DetailsDialog.vue'
import EditTextDialog from '../components/EditTextDialog.vue'
import NoticeBox from '../components/NoticeBox.vue'
import PageHeader from '../components/PageHeader.vue'
import SetupHistory from '../components/SetupHistory.vue'
import { approvalHold, approvalRequest } from '../logic/approval'
import { channelOf } from '../logic/fields'
import { approvalErrorText, blockerText, errorText, warningText, type ErrorText, type Fix } from '../wording/problems'

const props = defineProps<{ campaign: Campaign; act: Act }>()
const emit = defineEmits<{ reuse: []; /** A dialog has something that is not saved. */ editing: [open: boolean] }>()

/* --- one change at a time --- */
type Place = Channel | 'audience' | 'approval'
const running = ref<Action['type'] | null>(null)
const saved = ref(false)
const failure = ref<{ place: Place; text: ErrorText } | null>(null)

async function run(action: Action) {
  if (running.value) throw new Error('another change is being saved')
  running.value = action.type
  saved.value = false
  failure.value = null
  try {
    await props.act(action)
    saved.value = true
  } finally {
    running.value = null
  }
}
/** For everything without a dialog: the error is shown where the change was made. */
async function change(place: Place, action: Action) {
  if (running.value) return
  try {
    await run(action)
  } catch (e) {
    failure.value = { place, text: action.type === 'approve' ? approvalErrorText(e) : errorText(e) }
  }
}

/**
 * An open edit. It keeps the version it started from, also if a newer state arrives.
 * Otherwise it could silently replace what somebody else saved.
 */
interface Edit {
  version: number
  /** The latest version is shown beside the edit, so saving again is a decision. */
  conflict: boolean
}
async function saveEdit(edit: Edit, action: (version: number) => Action) {
  try {
    await run(action(edit.conflict ? props.campaign.version : edit.version))
  } catch (e) {
    if (isConflict(e)) edit.conflict = true
    throw e
  }
}

/* --- channels --- */
const person = ref(0)
const customers = computed(() => props.campaign.channels.find((c) => c.previews.length > 0)?.previews.map((p) => p.customer) ?? [])
const asking = ref<Partial<Record<Channel, 'write' | 'shorten'>>>({})
// The answer is only valid for the text that was on the screen. The version cannot
// decide that: answering the question of one channel raises it for the other one.
watch(
  () => props.campaign.channels.map((c) => ({ channel: c.channel, text: JSON.stringify(c.message) })),
  (now, before) => now.forEach((c, i) => c.text !== before[i]?.text && delete asking.value[c.channel]),
)
const editing = ref<(Edit & { channel: Channel; message: Message | null }) | null>(null)

const ofChannel = <T extends Problem>(list: T[], channel: Channel) => list.filter((p) => channelOf(p.field) === channel)
const shownElsewhere = (p: Problem) => channelOf(p.field) !== null

async function fix(s: ChannelState, what: Fix['do']) {
  if (what === 'edit') {
    editing.value = { channel: s.channel, message: s.message, version: props.campaign.version, conflict: false }
  } else if (what === 'count_again' || what === 'audience') {
    await fixAudience(what)
  } else if (what === 'keep') {
    await change(s.channel, { type: 'keep', version: props.campaign.version, channel: s.channel })
    // The button is gone. What is said about the text now takes the focus.
    await nextTick()
    document.querySelector<HTMLElement>(`#notices-${s.channel} .notice`)?.focus()
  } else if (s.message) {
    // Nobody says who wrote the text, so it is never replaced without asking.
    asking.value[s.channel] = what
    await nextTick()
    document.getElementById(`keep-${s.channel}`)?.focus()
  } else {
    await write(s.channel, false)
  }
}
async function write(channel: Channel, shorten: boolean) {
  if (running.value) return
  delete asking.value[channel]
  await change(channel, { type: 'write', version: props.campaign.version, channel, shorten })
}
const textOf = (channel: Channel) => props.campaign.channels.find((c) => c.channel === channel)?.message ?? null
async function toggle(s: ChannelState) {
  delete asking.value[s.channel]
  const channels = props.campaign.channels.filter((c) => (c === s ? !c.selected : c.selected)).map((c) => c.channel)
  await change(s.channel, { type: 'select_channels', version: props.campaign.version, channels })
}
async function save(message: Message) {
  const edit = editing.value
  if (!edit) return
  await saveEdit(edit, (version) => ({ type: 'save_message', version, channel: edit.channel, message }))
  delete asking.value[edit.channel]
}

/* --- audience and message details --- */
const setting = ref<(Edit & { dialog: 'audience' | 'details' }) | null>(null)
function open(dialog: 'audience' | 'details') {
  if (!running.value) setting.value = { dialog, version: props.campaign.version, conflict: false }
}
async function fixAudience(what: Fix['do']) {
  if (what === 'audience') open('audience')
  if (what === 'count_again') await change('audience', { type: 'count_again', version: props.campaign.version })
}
async function saveRule(rule: Rule, changed: boolean) {
  if (setting.value && changed) await saveEdit(setting.value, (version) => ({ type: 'edit', version, rule }))
}
async function saveIntent(intent: Intent) {
  if (setting.value) await saveEdit(setting.value, (version) => ({ type: 'edit', version, intent }))
}
/** The new number is what the marketer waits for, so it gets the focus. */
async function audienceSaved() {
  setting.value = null
  await nextTick()
  document.getElementById('audience')?.focus()
}

watch(() => editing.value !== null || setting.value !== null, (open) => emit('editing', open))

/* --- approval --- */
// An acceptance is only valid for the audience that was on the screen.
const accepted = ref<string[]>([])
watch(() => props.campaign.snapshot?.id, () => (accepted.value = []))

const hold = computed(() =>
  approvalHold({
    blockers: props.campaign.blockers,
    warnings: props.campaign.warnings,
    acknowledged: accepted.value,
    saving: running.value !== null,
    unsaved: editing.value !== null || setting.value !== null,
    asking: props.campaign.channels.filter((c) => c.selected && asking.value[c.channel]).map((c) => c.channel),
  }),
)
const approve = () => {
  if (!hold.value) void change('approval', { type: 'approve', request: approvalRequest(props.campaign, accepted.value) })
}

const pageBlockers = computed(() => props.campaign.blockers.filter((b) => !shownElsewhere(b)))
const pageWarnings = computed(() => props.campaign.warnings.filter((w) => !shownElsewhere(w) || w.requires_acknowledgement))

function show(target: Element | null | undefined) {
  if (!(target instanceof HTMLElement)) return
  target.scrollIntoView({ block: 'center' })
  target.focus({ preventScroll: true })
  target.classList.remove('flash')
  void target.offsetWidth // starts the animation again
  target.classList.add('flash')
}
function goto(problem: Problem) {
  const channel = channelOf(problem.field)
  const title = blockerText(problem).title
  const notices = [...document.querySelectorAll(channel ? `#notices-${channel} .notice` : '#page-notices .notice')]
  show(notices.find((n) => n.textContent?.includes(title)) ?? notices[0])
}
function explain() {
  const h = hold.value
  if (h?.kind === 'problems' && h.problems[0]) goto(h.problems[0])
  else if (h?.kind === 'writing') show(document.querySelector(`#notices-${h.channels[0]} .notice`))
  else if (h?.kind === 'asking') document.getElementById(`keep-${h.channels[0]}`)?.focus()
  else if (h?.kind === 'acknowledge') document.querySelector<HTMLElement>('.accept input:not(:checked)')?.focus()
}

/* --- header --- */
const clipped = ref(false)
const viewingBrief = ref(false)
</script>

<template>
  <div class="frame">
    <PageHeader :title="campaign.title" @clipped="clipped = $event">
      <template #state><template v-if="saved && !running"><AppIcon name="cloud" />Saved</template></template>
      <template #tools>
        <button type="button" class="button" @click="viewingBrief = true"><AppIcon name="note" />View brief</button>
        <label v-if="customers.length > 0" class="button person">
          <AppIcon name="person" /><span class="muted">Synthetic example</span><b>{{ customers[person]?.first_name }}</b
          ><AppIcon name="down" />
          <select v-model="person" aria-label="Preview with a synthetic customer">
            <option v-for="(p, i) in customers" :key="i" :value="i">{{ p.first_name }} {{ p.last_name }}, {{ p.city }}</option>
          </select>
        </label>
      </template>
    </PageHeader>

    <AudienceSummary :campaign :show-goal="clipped || campaign.title !== campaign.intent?.message_goal" @audience="open('audience')" @details="open('details')" />

    <div v-if="pageBlockers.length > 0 || failure?.place === 'audience'" id="page-notices" class="notices">
      <NoticeBox v-for="b in pageBlockers" :key="`${b.code} ${b.field}`" kind="problem" :title="blockerText(b).title" :detail="blockerText(b).detail">
        <template v-if="blockerText(b).fixes.length > 0" #actions>
          <button
            v-for="f in blockerText(b).fixes"
            :key="f.do"
            type="button"
            class="button"
            :aria-disabled="running !== null || undefined"
            @click="fixAudience(f.do)"
          >
            <AppIcon :name="f.icon" />{{ f.do === 'count_again' && running === 'count_again' ? 'Counting…' : f.label }}
          </button>
        </template>
      </NoticeBox>
      <NoticeBox v-if="failure?.place === 'audience'" kind="problem" role="alert" :title="failure.text.title" :detail="failure.text.detail" />
    </div>

    <div class="board">
      <ChannelPanel
        v-for="s in campaign.channels"
        :key="s.channel"
        :state="s"
        :blockers="ofChannel(campaign.blockers, s.channel)"
        :warnings="ofChannel(campaign.warnings, s.channel)"
        :lengths="campaign.lengths"
        :person
        :language="campaign.intent?.language"
        :asking="asking[s.channel] ?? null"
        :error="failure?.place === s.channel ? failure.text : null"
        :busy="running !== null"
        @toggle="toggle(s)"
        @fix="fix(s, $event)"
        @keep="delete asking[s.channel]"
        @replace="write(s.channel, asking[s.channel] === 'shorten')"
      />
    </div>

    <div v-if="pageWarnings.length > 0 || failure?.place === 'approval'" class="notices warnings">
      <NoticeBox v-for="w in pageWarnings" :key="`${w.code} ${w.field}`" kind="warning" :title="warningText(w).title" :detail="warningText(w).detail">
        <label v-if="w.requires_acknowledgement" class="accept">
          <input v-model="accepted" type="checkbox" :value="w.code" />
          {{ w.code === 'large_audience' ? 'I understand and want to send to this audience.' : 'I understand and want to continue.' }}
        </label>
        <template v-if="warningText(w).fixes.some((f) => f.do === 'audience')" #actions>
          <button type="button" class="button" :aria-disabled="running !== null || undefined" @click="fixAudience('audience')">
            <AppIcon name="people" />Edit audience
          </button>
        </template>
      </NoticeBox>
      <NoticeBox v-if="failure?.place === 'approval'" kind="problem" role="alert" :title="failure.text.title" :detail="failure.text.detail" />
    </div>

    <ApprovalBar :channels="campaign.channels" :hold :approving="running === 'approve'" @approve="approve" @goto="goto" @explain="explain" />
    <SetupHistory :history="campaign.history" />

    <BriefDialog v-if="viewingBrief" :brief="campaign.brief" @close="viewingBrief = false" @reuse="emit('reuse')" />
    <AudienceDialog
      v-if="setting?.dialog === 'audience' && campaign.rule"
      title="Edit audience"
      note="A different audience marks your messages as outdated."
      button="Save and count"
      busy-text="Counting…"
      :rule="campaign.rule"
      :assumptions="campaign.assumptions"
      :latest="setting.conflict ? campaign.rule : undefined"
      :save="saveRule"
      @close="setting = null"
      @saved="audienceSaved"
    />
    <DetailsDialog
      v-if="setting?.dialog === 'details' && campaign.intent"
      :intent="campaign.intent"
      :latest="setting.conflict ? campaign.intent : undefined"
      :save="saveIntent"
      @close="setting = null"
    />
    <EditTextDialog
      v-if="editing"
      :channel="editing.channel"
      :message="editing.message"
      :latest="editing.conflict ? textOf(editing.channel) : undefined"
      :language="campaign.intent?.language"
      :save
      @close="editing = null"
    />
  </div>
</template>

<style scoped>
.board {
  display: grid;
  grid-template-columns: minmax(0, 46fr) minmax(0, 54fr);
  min-height: clamp(460px, 60vh, 640px);
  border: 1px solid var(--line);
  border-radius: 15px;
  background: var(--surface);
  box-shadow: 0 12px 32px -25px #27453849;
}
.board > * + * {
  border-left: 1px solid var(--line);
}
.notices {
  display: grid;
  gap: 8px;
  margin-bottom: 14px;
}
.warnings {
  margin: 14px 0 0;
}
.person {
  position: relative;
}
.person .muted {
  font-weight: 450;
}
.person b {
  max-width: 170px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.person select {
  position: absolute;
  inset: 0;
  width: 100%;
  opacity: 0;
}
.person:focus-within {
  outline: 3px solid var(--focus);
  outline-offset: 3px;
}
.accept {
  display: flex;
  align-items: center;
  gap: 9px;
  min-height: 28px;
  margin-top: 5px;
  color: var(--ink);
  font-size: 14.5px;
  font-weight: 600;
  cursor: pointer;
}
.accept input {
  flex: none;
  width: 19px;
  height: 19px;
  margin: 0;
  accent-color: var(--primary);
}
@media (min-width: 1051px) and (max-height: 815px) {
  .board {
    min-height: 400px;
  }
}
@media (max-width: 1050px) {
  .board {
    min-height: 0;
  }
}
@media (max-width: 800px) {
  .board {
    grid-template-columns: minmax(0, 1fr);
  }
  .board > * + * {
    border-left: 0;
    border-top: 1px solid var(--line);
  }
}
@media (max-width: 460px) {
  .person {
    flex: 1;
  }
  .person b {
    flex: none;
    max-width: 90px;
  }
}
</style>
