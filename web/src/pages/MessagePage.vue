<script setup lang="ts">
import RailButton from '../components/RailButton.vue'
import type { ErrorText } from '../wording/problems'

defineProps<{ text: ErrorText; canRetry?: boolean }>()
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <div class="frame">
    <RailButton />
    <section role="alert">
      <h1 tabindex="-1">{{ text.title }}</h1>
      <p class="muted">{{ text.detail }}</p>
      <button v-if="canRetry" type="button" class="button" @click="emit('retry')">Try again</button>
      <RouterLink v-else class="button" to="/">New campaign</RouterLink>
    </section>
  </div>
</template>

<style scoped>
.frame {
  padding-top: 20px;
}
section {
  max-width: 705px;
  margin: 12vh auto;
}
h1 {
  font-size: 32px;
}
p {
  margin: 10px 0 20px;
}
</style>
