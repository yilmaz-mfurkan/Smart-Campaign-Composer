<script setup lang="ts">
import { ICONS, type IconName } from './icons'
defineProps<{ name: IconName }>()
</script>

<template>
  <svg class="icon" aria-hidden="true" viewBox="0 0 24 24"><path :d="ICONS[name]" /></svg>
</template>

<style>
/* Not scoped and with no weight, so that a parent can set another size. */
:where(.icon) {
  width: 18px;
  height: 18px;
  flex: none;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.85;
  stroke-linecap: round;
  stroke-linejoin: round;
}
</style>
