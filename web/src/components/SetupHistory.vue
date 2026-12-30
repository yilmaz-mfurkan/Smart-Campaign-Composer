<script setup lang="ts">
import type { Round } from '../api/types'
import { answerText, questionText } from '../wording/questions'

defineProps<{ history: Round[] }>()
</script>

<template>
  <section v-if="history.length > 0" id="answers" tabindex="-1" aria-labelledby="answers-title">
    <h2 id="answers-title">Your answers during setup</h2>
    <p>Answers from before the messages were written. The current audience and offer are above.</p>
    <dl>
      <template v-for="round in history" :key="round.clarification.id">
        <div v-for="q in round.clarification.questions" :key="q.id">
          <dt>
            {{ questionText(q).heading }}<small v-if="q.quote || q.criteria" class="written">{{ questionText(q).about }}</small>
          </dt>
          <dd class="written">{{ answerText(q, round.submission) }}</dd>
        </div>
      </template>
    </dl>
  </section>
</template>

<style scoped>
section {
  padding: 18px 0 34px;
  border-top: 1px solid var(--line);
  scroll-margin-top: 12px;
}
h2 {
  font-size: 18px;
}
p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--muted);
}
dl {
  margin-top: 10px;
}
dl div {
  display: grid;
  grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
  gap: 3px 24px;
  padding: 11px 0;
}
dl div + div {
  border-top: 1px solid var(--line);
}
dt {
  font-size: 14px;
  color: var(--muted);
}
dt small {
  display: block;
}
dd {
  font-weight: 650;
}
@media (max-width: 680px) {
  dl div {
    grid-template-columns: 1fr;
  }
}
</style>
