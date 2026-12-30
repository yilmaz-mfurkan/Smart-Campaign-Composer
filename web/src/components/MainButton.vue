<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import type { IconName } from './icons'

const props = defineProps<{
  icon?: IconName
  /** Cannot be used now. It can still be pressed, and then shows what is missing. */
  unavailable?: boolean
  /** ID of the visible reason. */
  reason?: string
  busy?: boolean
  /** For a dialog. */
  small?: boolean
}>()
const emit = defineEmits<{ press: []; explain: [] }>()

function press() {
  if (props.busy) return
  if (props.unavailable) emit('explain')
  else emit('press')
}
</script>

<template>
  <button
    type="button"
    class="main"
    :class="{ off: unavailable, small }"
    :aria-disabled="unavailable || busy || undefined"
    :aria-describedby="unavailable ? reason : undefined"
    @click="press"
  >
    <AppIcon v-if="icon" :name="icon" /><slot />
  </button>
</template>

<style scoped>
.main {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  min-height: 49px;
  padding: 12px 20px;
  border: 0;
  border-radius: 10px;
  background: var(--primary);
  color: #fff;
  font-size: 15px;
  font-weight: 650;
  line-height: 1.3;
  transition: background 0.16s, color 0.16s;
}
.main:hover {
  background: var(--primary-hover);
}
.main.off {
  background: var(--unavailable);
  color: var(--on-unavailable);
  cursor: help;
}
.small {
  min-width: 128px;
  min-height: 39px;
  padding: 8px 16px;
  font-size: 14px;
}
@media (max-width: 680px) {
  .main:not(.small) {
    width: 100%;
  }
}
</style>
