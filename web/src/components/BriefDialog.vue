<script setup lang="ts">
import AppDialog from './AppDialog.vue'

defineProps<{ brief: string }>()
const emit = defineEmits<{ close: []; reuse: [] }>()
</script>

<template>
  <AppDialog title="Campaign brief" @close="emit('close')">
    <p class="written brief">{{ brief }}</p>
    <template #actions="{ close }">
      <button type="button" class="button" @click="emit('reuse')">Start a new campaign with this brief</button>
      <button type="button" class="button" @click="close">Close</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.brief {
  padding: 16px 18px;
  border-radius: 10px;
  background: var(--bg);
  font-size: 17px;
  line-height: 1.6;
}
</style>
