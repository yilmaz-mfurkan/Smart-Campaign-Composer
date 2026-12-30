<script setup lang="ts">
import type { Problem } from '../api/types'
import { fieldText } from '../wording/fields'
import AppIcon from './AppIcon.vue'

defineProps<{ field: string; problem: Problem | undefined; /** No field can take the focus. */ alone?: boolean }>()
</script>

<template>
  <p v-if="problem" :tabindex="alone ? -1 : undefined" :data-problem="alone || undefined"><AppIcon name="issue" />{{ fieldText(field, problem) }}</p>
</template>

<style scoped>
p {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  color: var(--problem);
  font-size: 13px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
svg {
  flex: none;
  width: 16px;
  height: 16px;
  margin-top: 2px;
}
</style>
