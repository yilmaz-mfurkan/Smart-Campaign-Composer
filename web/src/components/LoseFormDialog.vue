<script setup lang="ts">
import AppDialog from './AppDialog.vue'

defineProps<{ title: string; detail: string; /** What happens to the page if the form may be lost. */ button: string }>()
const emit = defineEmits<{ answer: [lose: boolean] }>()
</script>

<template>
  <AppDialog :title @close="emit('answer', false)">
    <p>{{ detail }}</p>
    <template #actions="{ close }">
      <button type="button" class="button" @click="close">Keep editing</button>
      <button type="button" class="button" @click="emit('answer', true)">{{ button }}</button>
    </template>
  </AppDialog>
</template>
