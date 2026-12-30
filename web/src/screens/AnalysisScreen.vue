<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef } from 'vue'
import { isConflict } from '../api/error'
import type { Act, Campaign, Intent, Rule } from '../api/types'
import AppIcon from '../components/AppIcon.vue'
import MainButton from '../components/MainButton.vue'
import ManualSetup from '../components/ManualSetup.vue'
import NoticeBox from '../components/NoticeBox.vue'
import RailButton from '../components/RailButton.vue'
import { analysisErrorText, errorText, type ErrorText } from '../wording/problems'

const props = defineProps<{ campaign: Campaign; act: Act }>()
const emit = defineEmits<{ reuse: [] }>()

const failure = computed(() => (props.campaign.status === 'analysis_failed' ? analysisErrorText(props.campaign.error) : null))

const busy = ref(false)
const error = ref<ErrorText | null>(null)
async function retry() {
  busy.value = true
  error.value = null
  try {
    await props.act({ type: 'analyze', version: props.campaign.version })
  } catch (e) {
    error.value = errorText(e)
  } finally {
    busy.value = false
  }
}

/* --- without the AI --- */
const manual = ref<{ version: number } | null>(null)
const showing = ref(false)
const heading = useTemplateRef<HTMLElement>('heading')
async function show(on: boolean) {
  manual.value ??= { version: props.campaign.version }
  showing.value = on // "Back" only hides the form, so nothing typed is lost
  await nextTick()
  window.scrollTo(0, 0)
  heading.value?.focus({ preventScroll: true })
}
async function setUp(rule: Rule, intent: Intent) {
  const form = manual.value!
  try {
    await props.act({ type: 'edit', version: form.version, rule, intent })
  } catch (e) {
    // The error is shown, and there is no other version of these values to compare.
    if (isConflict(e)) form.version = props.campaign.version
    throw e
  }
}
</script>

<template>
  <div class="frame">
    <div class="crumb"><RailButton /><AppIcon name="note" />New campaign</div>
    <section>
      <template v-if="failure && showing">
        <h1 ref="heading" tabindex="-1">Set up your campaign</h1>
        <p class="muted">No message is written yet. You can write each one yourself or with AI in the next step.</p>
      </template>
      <template v-else-if="failure">
        <h1 ref="heading" tabindex="-1">{{ failure.title }}</h1>
        <p class="muted">{{ failure.detail }}</p>
      </template>
      <template v-else>
        <h1 tabindex="-1">Reading your brief<span class="dots" aria-hidden="true"><i /><i /><i /></span></h1>
        <p class="muted">You can leave this page and come back. Reading continues.</p>
      </template>
      <blockquote class="written">{{ campaign.brief }}</blockquote>
      <NoticeBox v-if="error && !showing" kind="problem" role="alert" :title="error.title" :detail="error.detail" />
      <ManualSetup v-if="failure && manual" v-show="showing" :save="setUp" @back="show(false)" />
      <div v-if="failure && !showing" class="row wrap buttons">
        <span class="row wrap">
          <button type="button" class="button" :aria-disabled="busy || undefined" @click="busy || show(true)">Set up manually</button>
          <button type="button" class="button quiet" @click="emit('reuse')">Start a new campaign with this brief</button>
        </span>
        <MainButton icon="redo" :busy @press="retry">{{ busy ? 'Starting…' : 'Try again' }}</MainButton>
      </div>
    </section>
  </div>
</template>

<style scoped>
.crumb {
  display: flex;
  align-items: center;
  gap: 9px;
  padding-top: clamp(16px, 2.8vh, 28px);
  font-size: 14px;
  font-weight: 600;
  color: var(--muted);
}
section {
  max-width: 705px;
  margin: clamp(28px, 9vh, 120px) auto 40px;
}
h1 {
  font-size: clamp(30px, 2.8vw, 40px);
  line-height: 1.12;
  letter-spacing: -0.055em;
}
h1:focus {
  outline: none;
}
p {
  margin-top: 12px;
  font-size: 16px;
}
blockquote {
  margin: 24px 0;
  padding: 18px 20px;
  border: 1px solid var(--line);
  border-radius: 14px;
  color: var(--muted);
  font-size: 16px;
  line-height: 1.6;
}
.buttons {
  justify-content: space-between;
  gap: 12px;
  margin-top: 20px;
}
.dots {
  display: inline-flex;
  gap: 5px;
  margin-left: 10px;
}
.dots i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--primary);
  animation: wait 1.4s ease-in-out infinite;
}
.dots i:nth-child(2) {
  animation-delay: 0.2s;
}
.dots i:nth-child(3) {
  animation-delay: 0.4s;
}
@keyframes wait {
  50% {
    opacity: 0.25;
  }
}
</style>
