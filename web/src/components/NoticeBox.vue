<script setup lang="ts">
import AppIcon from './AppIcon.vue'
import type { IconName } from './icons'

export type NoticeKind = 'problem' | 'warning' | 'good' | 'neutral'
defineProps<{ kind: NoticeKind; title: string; detail?: string }>()

const ICON: Record<NoticeKind, IconName> = { problem: 'issue', warning: 'alert', good: 'ok', neutral: 'info' }
</script>

<template>
  <!-- Can receive the focus, because approval leads to a problem. -->
  <div class="notice" :class="kind" tabindex="-1">
    <AppIcon :name="ICON[kind]" />
    <div class="text">
      <strong>{{ title }}</strong>
      <p v-if="detail">{{ detail }}</p>
      <slot />
    </div>
    <div v-if="$slots.actions" class="actions"><slot name="actions" /></div>
  </div>
</template>

<style scoped>
.notice {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: 8px;
  padding: 12px 14px;
  border-radius: 11px;
}
.notice > .icon {
  margin-top: 2px;
}
.text {
  flex: 1 1 200px;
  min-width: 0;
  overflow-wrap: anywhere;
}
.text strong {
  display: block;
  font-size: 14.5px;
  line-height: 1.4;
}
.text p {
  margin-top: 2px;
  font-size: 13px;
  line-height: 1.45;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  align-self: center;
  gap: 7px;
}
.actions :deep(.button) {
  min-height: 34px;
  padding: 5px 10px;
  font-size: 13px;
}
.problem {
  background: var(--problem-bg);
  color: var(--problem);
}
.warning {
  background: var(--warning-bg);
  color: var(--warning);
}
.good {
  background: var(--good-bg);
  color: var(--good);
}
.neutral {
  background: #eef4f1;
  color: var(--muted);
}
.neutral strong {
  color: #33504a;
}
</style>
