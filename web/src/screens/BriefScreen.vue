<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Config } from '../api/types'
import AppIcon from '../components/AppIcon.vue'
import EnvelopeArt from '../components/EnvelopeArt.vue'
import MainButton from '../components/MainButton.vue'
import NoticeBox from '../components/NoticeBox.vue'
import RailButton from '../components/RailButton.vue'
import { length, LIMITS } from '../logic/text'
import { count, number } from '../wording/format'
import type { ErrorText } from '../wording/problems'

const props = defineProps<{ examples: Config['examples']; busy: boolean; error: ErrorText | null }>()
const brief = defineModel<string>({ required: true })
const emit = defineEmits<{ submit: [] }>()

const field = ref<HTMLTextAreaElement>()
const size = computed(() => length(brief.value))
const over = computed(() => size.value - LIMITS.brief)
const ready = computed(() => brief.value.trim() !== '' && over.value <= 0)

/** The example that would replace text of the marketer. */
const replacing = ref<string | null>(null)
function choose(example: string) {
  if (props.busy) return
  const own = brief.value.trim() !== '' && !props.examples.some((e) => e.brief === brief.value)
  if (own) replacing.value = example
  else fill(example)
}
function fill(example: string) {
  brief.value = example
  replacing.value = null
  field.value?.focus()
}
</script>

<template>
  <div class="frame">
    <div class="crumb"><RailButton /><AppIcon name="note" />New campaign</div>
    <section class="start">
      <div class="welcome">
        <div>
          <h1 tabindex="-1">What are you planning?</h1>
          <p>Describe who you want to reach and what you’re offering. You’ll review the audience and messages before anything goes out.</p>
        </div>
        <EnvelopeArt class="art" />
      </div>

      <div class="writer">
        <label for="brief">Campaign brief</label>
        <textarea
          id="brief"
          ref="field"
          v-model="brief"
          rows="5"
          :readonly="busy"
          aria-describedby="brief-size"
          placeholder="Tell recent customers about our new coffee collection…"
        />
        <div class="foot">
          <span id="brief-size" :class="{ over: over > 0 }">{{
            over > 0 ? `Remove ${count(over, 'character')}` : `${number(size)} / ${number(LIMITS.brief)} characters`
          }}</span>
          <MainButton icon="spark" :busy :unavailable="!ready" reason="brief-size" @press="emit('submit')" @explain="field?.focus()">
            {{ busy ? 'Preparing…' : 'Prepare campaign' }}
          </MainButton>
        </div>
      </div>
      <NoticeBox v-if="error" class="below" kind="problem" role="alert" :title="error.title" :detail="error.detail" />
      <NoticeBox v-if="replacing" class="below" kind="warning" title="Replace your brief with this example?" detail="Your text will be lost.">
        <template #actions>
          <button type="button" class="button" @click="replacing = null">Keep my text</button>
          <button type="button" class="button" @click="fill(replacing)">Use the example</button>
        </template>
      </NoticeBox>

      <div v-if="examples.length > 0" class="examples">
        <h2>Try an example</h2>
        <div class="row wrap">
          <button v-for="e in examples" :key="e.title" type="button" class="button" @click="choose(e.brief)">{{ e.title }}</button>
        </div>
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
.start {
  max-width: 770px;
  margin: clamp(28px, 7vh, 96px) auto 40px;
}
.welcome {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  margin-bottom: 26px;
}
h1 {
  font-size: clamp(30px, 3.05vw, 46px);
  line-height: 1.12;
  letter-spacing: -0.055em;
}
h1:focus {
  outline: none;
}
.welcome p {
  max-width: 52ch;
  margin-top: 12px;
  font-size: 16px;
  line-height: 1.55;
  color: var(--muted);
}
.art {
  flex: none;
  width: 25%;
}
.writer {
  padding: 22px 26px 20px;
  border: 1px solid #c2d5ca;
  border-radius: 17px;
  background: var(--surface);
  box-shadow: 0 10px 32px -22px #1b543b4a;
}
.writer:focus-within:has(textarea:focus-visible) {
  box-shadow: 0 0 0 2px var(--focus);
}
label {
  font-weight: 680;
}
textarea {
  display: block;
  width: 100%;
  min-height: 111px;
  margin: 12px 0 16px;
  padding: 0;
  border: 0;
  outline: 0;
  resize: vertical;
  background: none;
  font-size: 18px;
  line-height: 1.55;
}
textarea::placeholder {
  color: #687b72;
}
.foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-top: 16px;
  border-top: 1px solid var(--line);
  font-size: 13px;
  color: var(--muted);
}
.over {
  font-weight: 650;
  color: var(--problem);
}
.below {
  margin-top: 14px;
}
.examples {
  margin-top: 26px;
}
.examples h2 {
  margin-bottom: 12px;
  font-size: 16px;
  letter-spacing: -0.015em;
}
@media (max-width: 680px) {
  .art {
    display: none;
  }
  .writer {
    padding: 16px;
  }
  .examples .button {
    width: 100%;
    justify-content: start;
  }
}
</style>
