<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ChannelState, Problem } from '../api/types'
import type { Hold } from '../logic/approval'
import { count, join, number } from '../wording/format'
import { channelWord } from '../wording/names'
import { blockerText } from '../wording/problems'
import AppIcon from './AppIcon.vue'
import MainButton from './MainButton.vue'

const props = defineProps<{ channels: ChannelState[]; hold: Hold | null; approving: boolean }>()
const emit = defineEmits<{ approve: []; goto: [Problem]; explain: [] }>()

const selected = computed(() => props.channels.filter((c) => c.selected))
const receiving = computed(() => selected.value.filter((c) => c.recipients > 0))
const silent = computed(() => selected.value.filter((c) => c.recipients === 0))
const messages = computed(() => receiving.value.reduce((n, c) => n + c.recipients, 0))

const heading = computed(() => {
  if (selected.value.length === 0) return 'Choose a channel'
  if (receiving.value.length === 0) return 'No recipients'
  return receiving.value
    .map((c) => (c.channel === 'sms' ? `${number(c.recipients)} SMS` : count(c.recipients, 'email')))
    .join(' + ')
})
const detail = computed(() => {
  if (selected.value.length === 0) return 'Turn on SMS or email to continue.'
  if (receiving.value.length === 0) return 'Nothing would be sent.'
  const none = silent.value.map((c) => `No ${channelWord[c.channel]} will be sent, because no matching customer can receive it. `).join('')
  return `${none}Sending starts immediately and cannot be stopped.`
})

const problems = computed(() => (props.hold?.kind === 'problems' ? props.hold.problems : []))
const reason = computed(() => {
  const hold = props.hold
  switch (hold?.kind) {
    case 'writing':
      return `Writing ${join(hold.channels.map((c) => channelWord[c]))}…`
    case 'saving':
      return props.approving ? '' : 'Saving your changes…'
    case 'unsaved':
      return 'Save or discard your changes first'
    case 'asking':
      return `Keep or replace your ${join(hold.channels.map((c) => channelWord[c]))} first`
    case 'acknowledge':
      return hold.warnings.some((w) => w.code === 'large_audience') ? 'Accept the large audience to continue' : 'Accept the warning to continue'
  }
  return ''
})

const open = ref(false)
watch(problems, () => (open.value = false))
function showProblems() {
  const [first] = problems.value
  if (problems.value.length > 1) open.value = !open.value
  else if (first) emit('goto', first)
}
function choose(problem: Problem) {
  open.value = false
  emit('goto', problem)
}
</script>

<template>
  <section class="approval" aria-label="Approval">
    <div class="what">
      <h2>{{ heading }}</h2>
      <p>{{ detail }}</p>
    </div>
    <div class="go">
      <div v-if="problems.length > 0" class="issues" @keydown.esc="open = false">
        <button id="hold" type="button" :aria-expanded="problems.length > 1 ? open : undefined" @click="showProblems">
          <AppIcon name="issue" />{{ count(problems.length, 'issue') }} to fix
        </button>
        <ul v-if="open">
          <li v-for="p in problems" :key="`${p.code} ${p.field}`">
            <button type="button" @click="choose(p)">{{ blockerText(p).title }}</button>
          </li>
        </ul>
      </div>
      <span v-else-if="reason" id="hold" class="reason">{{ reason }}</span>
      <MainButton icon="send" :unavailable="hold !== null && !approving" :busy="approving" reason="hold" @press="emit('approve')" @explain="emit('explain')">
        {{ approving ? 'Approving…' : messages > 0 ? `Approve and send ${count(messages, 'message')}` : 'Approve and send' }}
      </MainButton>
    </div>
  </section>
</template>

<style scoped>
.approval {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 20px;
  padding: 18px 0;
}
.what {
  min-width: 0;
}
h2 {
  font-size: 19px;
}
p {
  margin-top: 3px;
  font-size: 14px;
  color: var(--muted);
}
.go {
  flex: none;
  display: flex;
  align-items: center;
  gap: 16px;
}
.reason {
  font-size: 13px;
  font-weight: 650;
  color: var(--muted);
}
.issues {
  position: relative;
}
.issues button {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 4px 8px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--problem);
  font-size: 14px;
  font-weight: 650;
}
.issues button:hover {
  background: var(--problem-bg);
}
.issues ul {
  position: absolute;
  z-index: 6;
  right: 0;
  bottom: calc(100% + 8px);
  width: max-content;
  max-width: 80vw;
  padding: 6px;
  border: 1px solid var(--summary-line);
  border-radius: 11px;
  background: var(--surface);
  box-shadow: 0 12px 32px -18px #27453899;
}
.issues li button {
  width: 100%;
  text-align: left;
}
@media (max-width: 1050px) {
  .approval {
    flex-wrap: wrap;
  }
}
@media (max-width: 680px) {
  .go {
    flex: 1 1 100%;
    flex-wrap: wrap;
    gap: 8px;
  }
  .issues ul {
    right: auto;
    left: 0;
  }
}
</style>
