<script setup lang="ts">
import { inject } from 'vue'
import AppIcon from './AppIcon.vue'
import { RAIL } from './shell'

const rail = inject(RAIL)
</script>

<template>
  <button type="button" class="open-rail" :class="{ shown: rail?.collapsed.value }" aria-label="Open campaign list" @click="rail?.open()">
    <AppIcon name="bar" />
  </button>
</template>

<style scoped>
.open-rail {
  display: none;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  margin-left: -6px;
  border: 0;
  border-radius: 8px;
  background: none;
}
.shown {
  display: grid;
}
@media (max-width: 1050px) {
  .open-rail {
    display: grid;
  }
}
</style>
