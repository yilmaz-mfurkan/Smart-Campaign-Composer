<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Campaign } from '../api/types'
import { count, number, time } from '../wording/format'
import { languageName, toneName } from '../wording/names'
import { assumptionText, ruleText } from '../wording/rule'
import AppIcon from './AppIcon.vue'
import SentenceText from './SentenceText.vue'

const props = defineProps<{ campaign: Campaign; /** The title above does not show the whole goal. */ showGoal: boolean }>()
const emit = defineEmits<{ audience: []; details: [] }>()

const intent = computed(() => props.campaign.intent)
const snapshot = computed(() => props.campaign.snapshot)
const evidence = computed(() => props.campaign.offer_evidence)
const answers = computed(() => props.campaign.history.reduce((n, round) => n + round.clarification.questions.length, 0))
const everyone = computed(() => props.campaign.rule?.scope === 'ALL_CUSTOMERS')
const unsupported = computed(() => props.campaign.unsupported)
const toCheck = computed(() => unsupported.value.length > 0 || props.campaign.assumptions.length > 0)
/** The API sends no source for an offer that a person set. */
const setByYou = computed(() => intent.value?.offer.type === 'percent' && !evidence.value)
/** Shows after "Count again" that the audience is not the one that was reviewed. */
const changeText = ({ added, removed }: { added: number; removed: number }) =>
  added === 0 && removed === 0 ? 'No change since the last count' : `${number(added)} added, ${number(removed)} removed`
const source = ref(false)
const width = (n: number) => `${snapshot.value?.matched ? Math.min(100, (100 * n) / snapshot.value.matched) : 0}%`
</script>

<template>
  <div class="summary">
    <section class="strip" :class="{ joined: toCheck }" aria-label="Audience and offer">
      <div v-if="snapshot" class="size">
        <h2 id="audience" tabindex="-1"><AppIcon name="people" />{{ count(snapshot.matched, 'matching customer') }}</h2>
        <small>Counted at {{ time(snapshot.counted_at) }}</small>
        <small v-if="snapshot.change">{{ changeText(snapshot.change) }}</small>
      </div>
      <p v-if="campaign.rule" class="rule">
        <SentenceText :parts="ruleText(campaign.rule)" />&#32;<button id="edit-audience" type="button" class="link" @click="emit('audience')">Edit audience</button>
      </p>
      <div v-if="intent" class="offer">
        <strong>{{ intent.offer.type === 'percent' ? `${intent.offer.value}% off` : 'No offer' }}</strong>
        <button
          v-if="evidence || setByYou"
          type="button"
          class="source"
          aria-label="Where does this offer come from?"
          :aria-expanded="source"
          @click="source = !source"
          @keydown.esc="source = false"
        >
          <AppIcon name="info" />
        </button>
        <small>{{ languageName(intent.language) }} · {{ toneName(intent.tone) }}</small>
        <button type="button" class="link" @click="emit('details')">Edit details</button>
        <div v-if="source && (evidence || setByYou)" class="pop">
          <b>{{ !evidence ? 'Set by you' : evidence.source === 'answer' ? 'From your answer' : 'From your brief' }}</b>
          <q v-if="evidence" class="written">{{ evidence.quote }}</q>
        </div>
      </div>
      <dl v-if="snapshot" class="consent">
        <div v-for="[name, n] in [['SMS consent', snapshot.sms], ['Email consent', snapshot.email]] as const" :key="name">
          <dt>{{ name }}</dt>
          <dd>{{ number(n) }}</dd>
          <i aria-hidden="true"><b :style="{ width: width(n) }" /></i>
        </div>
      </dl>
      <p v-if="showGoal && intent" class="goal written"><b>Message goal</b> {{ intent.message_goal }}</p>
    </section>

    <section v-if="toCheck" class="check" :class="{ strong: unsupported.length > 0 }" aria-labelledby="check">
      <h2 id="check"><AppIcon :name="unsupported.length > 0 ? 'alert' : 'info'" />Please check</h2>
      <ul>
        <li v-for="criterion in unsupported" :key="criterion">
          <strong>Not used from your brief:</strong> “{{ criterion }}”.<template v-if="!everyone"> The audience may be larger.</template>
        </li>
        <li v-for="a in campaign.assumptions" :key="`${a.condition} ${a.field} ${a.value}`">
          <strong>Assumed:</strong> {{ assumptionText(a) }}, not exactly in your brief.
        </li>
      </ul>
      <a v-if="answers > 0" class="link" href="#answers">{{ answers === 1 ? 'Your answer' : `Your ${answers} answers` }}</a>
    </section>
  </div>
</template>

<style scoped>
.summary {
  margin-bottom: 16px;
}
.strip {
  display: grid;
  grid-template-columns: auto 1fr auto minmax(165px, 21%);
  align-items: center;
  column-gap: clamp(13px, 1.6vw, 25px);
  padding: 16px var(--pad);
  border: 1px solid #d1e3d9;
  border-radius: 14px;
  background: var(--summary);
  line-height: 1.4;
}
.strip > * + *:not(.goal) {
  align-self: stretch;
  align-content: center;
  border-left: 1px solid var(--summary-line);
  padding-left: clamp(13px, 1.6vw, 25px);
}
.joined {
  border-radius: 14px 14px 0 0;
  border-bottom: 0;
}
.size h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 19px;
}
.size svg {
  width: 21px;
  color: var(--primary);
}
.strip small {
  display: block;
  margin-top: 3px;
  color: var(--summary-muted);
}
.rule {
  min-width: 0;
  overflow-wrap: anywhere;
}
.offer {
  position: relative;
}
.source {
  display: inline-grid;
  place-items: center;
  width: 26px;
  height: 24px;
  padding: 0;
  border: 0;
  border-radius: 6px;
  background: none;
  color: var(--primary);
  vertical-align: middle;
}
.source svg {
  width: 16px;
}
.pop {
  position: absolute;
  z-index: 5;
  top: 30px;
  right: 0;
  width: 215px;
  padding: 11px 14px;
  border: 1px solid var(--summary-line);
  border-radius: 11px;
  background: var(--surface);
  box-shadow: 0 12px 32px -18px #27453899;
  font-size: 14px;
}
.pop b {
  display: block;
}
.consent {
  display: grid;
  gap: 8px;
}
.consent div {
  display: grid;
  grid-template-columns: 1fr auto;
  align-items: center;
  font-size: 12.5px;
  font-weight: 550;
  line-height: 1.15;
}
.consent dd {
  font-size: 14px;
  font-weight: 700;
}
.consent i {
  grid-column: 1 / -1;
  height: 4px;
  margin-top: 4px;
  border-radius: 4px;
  background: #c9ddd3;
  overflow: hidden;
}
.consent i b {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: #287963;
}
.consent div + div i b {
  background: #50868b;
}
.goal {
  grid-column: 1 / -1;
  margin-top: 12px;
  padding-top: 9px;
  border-top: 1px solid var(--summary-line);
  font-size: 14px;
}
.check {
  display: flex;
  align-items: center;
  gap: 8px 22px;
  padding: 8px var(--pad);
  border: 1px solid var(--check-line);
  border-radius: 0 0 14px 14px;
  background: var(--check-bg);
  font-size: 13.5px;
}
.check.strong {
  background: var(--check-strong-bg);
  border-color: var(--check-strong-line);
}
.check h2 {
  display: flex;
  align-items: center;
  gap: 7px;
  flex: none;
  font-size: 14px;
  letter-spacing: 0;
  color: var(--warning);
}
.check ul {
  flex: 1;
  display: flex;
  flex-wrap: wrap;
  gap: 3px 20px;
  min-width: 0;
}
.check li {
  min-width: 0;
  overflow-wrap: anywhere;
}
.check .link {
  flex: none;
  line-height: 24px;
}
@media (max-width: 1340px) {
  .strip {
    font-size: 14px;
  }
  .size h2 {
    font-size: 17px;
  }
}
@media (max-width: 900px) {
  .strip {
    grid-template-columns: auto 1fr auto;
    row-gap: 13px;
  }
  .strip .consent {
    grid-column: 1 / -1;
    grid-template-columns: 1fr 1fr;
    gap: 22px;
    padding: 0;
    border: 0;
  }
  .goal {
    margin-top: 0;
  }
  .check {
    flex-wrap: wrap;
  }
  .check ul {
    flex-basis: 100%;
    order: 2;
  }
  .check .link {
    margin-left: auto;
  }
}
@media (max-width: 680px) {
  .strip {
    grid-template-columns: 1fr auto;
  }
  .strip .rule {
    grid-column: 1 / -1;
    grid-row: 2;
    padding: 0;
    border: 0;
  }
}
@media (max-width: 360px) {
  .strip,
  .strip .consent {
    grid-template-columns: 1fr;
  }
  .strip .rule {
    grid-row: auto;
  }
  .strip .offer {
    padding: 0;
    border: 0;
  }
  .pop {
    right: auto;
    left: 0;
  }
}
</style>
