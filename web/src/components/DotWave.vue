<script setup lang="ts">
const dots = Array.from({ length: 19 }, (_, row) =>
  Array.from({ length: 42 }, (_, column) => ({
    x: (column * 6.5).toFixed(1),
    y: (45 + 5.6 * row + Math.sin(column * 0.13 + row * 0.096) * 29 - column * 0.45).toFixed(1),
    r: (1.75 - 0.065 * row).toFixed(2),
    opacity: (0.6 - 0.026 * row).toFixed(2),
  })),
).flat()
</script>

<template>
  <svg aria-hidden="true" viewBox="0 -8 249 176">
    <circle v-for="(dot, i) in dots" :key="i" v-once :cx="dot.x" :cy="dot.y" :r="dot.r" :opacity="dot.opacity" />
  </svg>
</template>

<style scoped>
svg {
  display: block;
  width: 100%;
  fill: #8ad4b3;
}
</style>
