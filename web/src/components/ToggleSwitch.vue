<script setup lang="ts">
const props = defineProps<{ on: boolean; label: string; busy?: boolean }>()
const emit = defineEmits<{ toggle: [] }>()
</script>

<template>
  <button
    type="button"
    class="switch"
    role="switch"
    :aria-checked="on"
    :aria-label="label"
    :aria-disabled="busy || undefined"
    @click="props.busy || emit('toggle')"
  />
</template>

<style scoped>
.switch {
  position: relative;
  flex: none;
  width: 36px;
  height: 28px;
  padding: 0;
  border: 0;
  background: none;
  border-radius: 8px;
}
.switch::before,
.switch::after {
  content: '';
  position: absolute;
  top: 50%;
  translate: 0 -50%;
}
.switch::before {
  inset-inline: 0;
  height: 21px;
  border-radius: 20px;
  background: var(--switch-off);
  transition: background 0.15s;
}
.switch::after {
  left: 3px;
  width: 15px;
  height: 15px;
  border-radius: 50%;
  background: #fff;
  transition: transform 0.15s;
}
.switch[aria-checked='true']::before {
  background: var(--primary);
}
.switch[aria-checked='true']::after {
  transform: translateX(15px);
}
.switch[aria-disabled] {
  opacity: 0.55;
}
</style>
