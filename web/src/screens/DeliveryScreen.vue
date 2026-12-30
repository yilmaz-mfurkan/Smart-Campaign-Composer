<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Campaign } from '../api/types'
import AppIcon from '../components/AppIcon.vue'
import BriefDialog from '../components/BriefDialog.vue'
import DeliveryPanel from '../components/DeliveryPanel.vue'
import PageHeader from '../components/PageHeader.vue'
import SentenceText from '../components/SentenceText.vue'
import { useLasting } from '../components/lasting'
import SetupHistory from '../components/SetupHistory.vue'
import { remainingOf, totals } from '../logic/delivery'
import { count, number, time } from '../wording/format'
import { CHANNEL, languageName, toneName } from '../wording/names'
import { ruleText } from '../wording/rule'

const props = defineProps<{ campaign: Campaign }>()
const emit = defineEmits<{ reuse: [] }>()

const finished = computed(() => props.campaign.status === 'completed')
const sum = computed(() => totals(props.campaign.delivery))
const everythingAccepted = computed(() => finished.value && sum.value.accepted === sum.value.messages)
const selected = computed(() => props.campaign.channels.filter((c) => c.selected))
const open = computed(() => props.campaign.delivery.filter((d) => remainingOf(d) > 0))
const paused = useLasting(() => open.value.length > 1 && open.value.every((d) => d.paused_until !== null), 3000)
const viewingBrief = ref(false)
</script>

<template>
  <div class="frame">
    <PageHeader :title="campaign.title">
      <template #state
        ><template v-if="campaign.approved_at"><AppIcon name="lock" />Approved at {{ time(campaign.approved_at) }}</template></template
      >
      <template #tools>
        <button type="button" class="button" @click="viewingBrief = true"><AppIcon name="note" />View brief</button>
      </template>
    </PageHeader>

    <div class="delivery">
      <div class="summary">
        <div>
          <p class="phase" role="status">
            <AppIcon :name="!finished ? 'send' : everythingAccepted ? 'ok' : 'info'" />{{
              finished ? 'Sending finished' : `Sending · ${number(sum.remaining)} remaining`
            }}
          </p>
          <p v-if="paused && !finished" class="muted">SMS and email are both paused. Sending continues automatically.</p>
          <p class="total">
            {{ number(sum.accepted) }} <span>of {{ number(sum.messages) }}</span>
          </p>
          <p class="muted">Messages accepted by the provider. We can’t verify arrival on a phone or in an inbox.</p>
          <p v-if="!finished" class="muted">You can close this page. Sending continues.</p>
        </div>
        <button v-if="finished" type="button" class="button" @click="emit('reuse')"><AppIcon name="plus" />Reuse brief</button>
      </div>

      <div class="panes">
        <DeliveryPanel v-for="d in campaign.delivery" :key="d.channel" :delivery="d" :finished />
      </div>

      <details>
        <summary>How to read these results</summary>
        <p><b>Waiting</b> can include messages that will be tried again. <b>Sending now</b> means that a request is in progress.</p>
        <p><b>Failed</b> messages were not accepted and will not be tried again. <b>Skipped</b> messages were not sent, because consent or contact details changed.</p>
        <p><b>Not confirmed</b> messages were accepted once or not at all. We could not find out which, and sending them again could create a duplicate.</p>
      </details>
      <details>
        <summary>View approved campaign</summary>
        <div class="approved">
          <p v-if="campaign.rule">
            <SentenceText :parts="ruleText(campaign.rule)" /><template v-if="campaign.snapshot"
              ><br /><span class="muted">{{ count(campaign.snapshot.matched, 'matching customer') }}</span></template
            >
          </p>
          <p v-if="campaign.intent">
            <strong>{{ campaign.intent.offer.type === 'percent' ? `${campaign.intent.offer.value}% off` : 'No offer' }}</strong> ·
            {{ languageName(campaign.intent.language) }} · {{ toneName(campaign.intent.tone) }}<br />
            <span class="muted written">{{ campaign.intent.message_goal }}</span>
          </p>
          <section v-for="c in selected" :key="c.channel">
            <h3>{{ CHANNEL[c.channel] }} · {{ count(c.recipients, 'recipient') }}</h3>
            <template v-if="c.message">
              <p v-if="c.message.subject" class="written" :lang="campaign.intent?.language">
                <strong>{{ c.message.subject }}</strong>
              </p>
              <p class="written" :lang="campaign.intent?.language">{{ c.message.body }}</p>
            </template>
          </section>
        </div>
        <SetupHistory :history="campaign.history" />
      </details>
    </div>
    <BriefDialog v-if="viewingBrief" :brief="campaign.brief" @close="viewingBrief = false" @reuse="emit('reuse')" />
  </div>
</template>

<style scoped>
.delivery {
  display: grid;
  gap: 20px;
  margin-bottom: 40px;
  padding: 24px 26px;
  border: 1px solid var(--line);
  border-radius: 18px;
  background: var(--surface);
}
.summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}
.phase {
  display: flex;
  align-items: center;
  gap: 7px;
  margin-bottom: 6px;
  font-weight: 650;
  color: var(--primary);
}
.total {
  font-size: 40px;
  font-weight: 700;
  line-height: 1.2;
  letter-spacing: -0.05em;
}
.total span {
  font-size: 24px;
  font-weight: 500;
  color: var(--muted);
}
.summary .muted {
  margin-top: 4px;
  font-size: 14px;
}
.panes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(365px, 100%), 1fr));
  gap: 18px;
}
details {
  padding-top: 16px;
  border-top: 1px solid var(--line);
}
summary {
  font-weight: 650;
}
details p {
  max-width: 78ch;
  margin-top: 9px;
  font-size: 14px;
}
.approved {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(340px, 100%), 1fr));
  gap: 14px 26px;
  margin: 6px 0 20px;
}
h3 {
  font-size: 15px;
}
@media (max-width: 680px) {
  .delivery {
    padding: 16px 13px;
  }
}
</style>
