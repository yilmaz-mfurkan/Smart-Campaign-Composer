<script setup lang="ts">
import type { Part } from '../wording/rule'
defineProps<{ parts: Part[] }>()
</script>

<template>
  <span
    ><template v-for="(part, i) in parts" :key="i"
      ><strong v-if="part.strong">{{ part.text }}</strong
      ><template v-else>{{ part.text }}</template></template
    ></span
  >
</template>
