<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import RailButton from './RailButton.vue'

const props = defineProps<{ title: string }>()
/** Tells whether two lines can show the whole title. */
const emit = defineEmits<{ clipped: [boolean] }>()

const heading = ref<HTMLElement>()
let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(([entry]) => {
    const h = entry?.target
    if (h) emit('clipped', h.scrollHeight > h.clientHeight + 3)
  })
  if (heading.value) observer.observe(heading.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <header>
    <div class="title">
      <RailButton />
      <h1 ref="heading" tabindex="-1" :title="props.title">{{ props.title }}</h1>
      <span class="state"><slot name="state" /></span>
    </div>
    <div class="row wrap tools"><slot name="tools" /></div>
  </header>
</template>

<style scoped>
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px 20px;
  padding: clamp(15px, 3.4vh, 42px) 0 clamp(14px, 2.6vh, 28px);
}
.title {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
h1 {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  min-width: 0;
  padding-bottom: 0.08em;
  font-size: clamp(24px, 2.22vw, 36px);
  letter-spacing: -0.045em;
  overflow-wrap: anywhere;
}
h1:focus {
  outline: none;
}
.state {
  flex: none;
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: var(--muted);
}
.state :deep(svg) {
  width: 16px;
}
.tools {
  flex: none;
}
@media (max-width: 800px) {
  header {
    flex-direction: column;
    align-items: stretch;
  }
  .title {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 0 8px;
  }
  .state {
    grid-column: 2;
  }
  .state:empty {
    display: none;
  }
}
</style>
