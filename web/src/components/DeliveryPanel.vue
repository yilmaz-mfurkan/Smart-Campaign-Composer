<script setup lang="ts">
import { computed } from 'vue'
import type { ChannelDelivery } from '../api/types'
import { pausedText } from '../wording/delivery'
import { messagesOf, remainingOf, STATUS_ORDER } from '../logic/delivery'
import { count, number } from '../wording/format'
import { CHANNEL, MESSAGE_STATUS } from '../wording/names'
import { useLasting } from './lasting'
import AppIcon from './AppIcon.vue'

const props = defineProps<{ delivery: ChannelDelivery; finished: boolean }>()
const name = computed(() => CHANNEL[props.delivery.channel])
const total = computed(() => messagesOf(props.delivery))
const done = computed(() => props.finished || remainingOf(props.delivery) === 0)
/** A short pause is normal and would only flicker. */
const paused = useLasting(() => props.delivery.paused_until !== null, 3000)
const unknown = computed(() => props.delivery.counts.unknown)
</script>

<template>
  <section class="pane" :aria-label="name">
    <header>
      <h2><AppIcon :name="delivery.channel" />{{ name }}</h2>
      <b v-if="total > 0" :class="{ done, paused: paused && !done }">{{ done ? 'Finished' : paused ? 'Paused' : 'Sending' }}</b>
    </header>
    <p v-if="total === 0" class="muted">No recipients. No message was created for this channel.</p>
    <template v-else>
      <div class="bar" aria-hidden="true">
        <template v-for="status in STATUS_ORDER" :key="status">
          <i v-if="delivery.counts[status] > 0" :class="status" :style="{ flexGrow: delivery.counts[status] }" />
        </template>
      </div>
      <p class="muted">{{ number(delivery.counts.sent) }} of {{ number(total) }} accepted by the provider</p>
      <dl>
        <div v-for="status in STATUS_ORDER" :key="status">
          <dt><i :class="status" aria-hidden="true" />{{ MESSAGE_STATUS[status] }}</dt>
          <dd>{{ number(delivery.counts[status]) }}</dd>
        </div>
      </dl>
      <p v-if="!done && paused" class="hint pause"><AppIcon name="alert" />{{ pausedText(delivery) }}</p>
      <p v-else-if="!done" class="hint"><AppIcon name="send" />{{ name }} is sending. Counts update automatically.</p>
      <p v-else-if="unknown > 0" class="hint unconfirmed">
        <AppIcon name="info" />{{ count(unknown, 'message') }} may have been accepted. We couldn’t confirm the result.
      </p>
    </template>
  </section>
</template>

<style scoped>
.pane {
  min-width: 0;
  padding: 18px var(--pad);
  border: 1px solid var(--line);
  border-radius: 14px;
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
h2 {
  display: flex;
  align-items: center;
  gap: 9px;
  font-size: 21px;
}
header b {
  font-size: 14px;
  color: var(--primary);
}
header .paused {
  color: var(--warning);
}
header .done {
  color: var(--muted);
}
.pane > .muted {
  margin-top: 10px;
  font-size: 14px;
}
.bar {
  display: flex;
  gap: 2px;
  height: 14px;
  margin-top: 16px;
  border-radius: 6px;
  overflow: hidden;
}
.bar i {
  flex-basis: 0;
  min-width: 4px;
}
/* Never by colour alone: stripes, outlines and a track. */
.sent {
  background: var(--part-sent);
}
.unknown {
  background: repeating-linear-gradient(135deg, var(--part-unknown) 0 2.5px, #fff 2.5px 4.5px);
  box-shadow: inset 0 0 0 1px var(--part-unknown);
}
.failed {
  background: var(--part-failed);
}
.skipped {
  background: #fff;
  box-shadow: inset 0 0 0 1.5px var(--part-skipped);
}
.sending {
  background: var(--part-sending);
}
.pending {
  background: var(--part-pending);
  box-shadow: inset 0 0 0 1px var(--part-pending-line);
}
dl {
  display: grid;
  /* Down the first column, then the second: results left, open ones right. */
  grid: repeat(3, auto) / auto-flow auto;
  gap: 9px 26px;
  margin-top: 16px;
  font-size: 14px;
}
dl div {
  display: flex;
  justify-content: space-between;
  gap: 8px;
}
dt {
  display: flex;
  align-items: center;
  gap: 8px;
}
dt i {
  flex: none;
  width: 11px;
  height: 11px;
  border-radius: 3px;
}
dd {
  font-size: 15px;
  font-weight: 700;
}
.hint {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-top: 16px;
  padding: 11px 14px;
  border-radius: 8px;
  background: #ecf6ef;
  color: #195546;
  font-size: 14px;
}
.pause {
  background: var(--warning-bg);
  color: var(--warning);
}
.unconfirmed {
  background: var(--unknown-bg);
  color: var(--unknown);
}
@media (max-width: 480px) {
  dl {
    grid: auto-flow / 1fr;
  }
}
</style>
