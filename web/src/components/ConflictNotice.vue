<script setup lang="ts">
import NoticeBox from './NoticeBox.vue'
</script>

<template>
  <NoticeBox kind="problem" role="alert" title="This campaign changed somewhere else" detail="Your edit is still here, but it is not saved.">
    <div class="latest">
      <b>Latest version</b>
      <slot />
    </div>
  </NoticeBox>
</template>

<style scoped>
.latest {
  margin-top: 9px;
  padding: 9px 12px;
  border-radius: 8px;
  background: var(--surface);
  color: var(--ink);
  font-size: 14px;
}
b {
  display: block;
  font-size: 12.5px;
  color: var(--muted);
}
</style>
