<script setup lang="ts">
import { nextTick, provide, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import type { CampaignListItem } from '../api/types'
import AppRail from './AppRail.vue'
import { RAIL, type ListState } from './shell'

defineProps<{ list: ListState; current?: string; llm?: string; link: (c: CampaignListItem) => string }>()
const emit = defineEmits<{ reload: [] }>()

const KEY = 'composer.rail'
const collapsed = ref(localStorage.getItem(KEY) === 'collapsed')
watch(collapsed, (hidden) => localStorage.setItem(KEY, hidden ? 'collapsed' : 'open'))

const drawer = ref<HTMLDialogElement>()
const aside = ref<HTMLElement>()

async function open() {
  if (window.matchMedia('(max-width: 1050px)').matches) return drawer.value?.showModal()
  collapsed.value = false
  await nextTick()
  aside.value?.querySelector('button')?.focus()
}
async function collapse() {
  collapsed.value = true
  await nextTick()
  document.querySelector<HTMLElement>('.open-rail')?.focus()
}
provide(RAIL, { collapsed, open })

const route = useRoute()
watch(() => route.fullPath, () => drawer.value?.close())
</script>

<template>
  <div class="shell" :class="{ collapsed }">
    <aside ref="aside">
      <AppRail :list :current :llm :link @hide="collapse" @reload="emit('reload')" />
    </aside>
    <main><slot /></main>
    <dialog ref="drawer" aria-label="Campaigns" @click.self="drawer?.close()">
      <AppRail in-drawer :list :current :llm :link @hide="drawer?.close()" @reload="emit('reload')" />
    </dialog>
  </div>
</template>

<style scoped>
.shell {
  display: grid;
  grid-template-columns: clamp(220px, 17.7vw, 275px) minmax(0, 1fr);
  min-height: 100dvh;
}
aside {
  position: sticky;
  top: 0;
  height: 100dvh;
}
.collapsed {
  grid-template-columns: minmax(0, 1fr);
}
.collapsed aside {
  display: none;
}
main {
  min-width: 0;
}
dialog {
  margin: 0;
  width: min(86vw, 305px);
  max-height: none;
  height: 100dvh;
  padding: 0;
  border: 0;
}
dialog::backdrop {
  background: #0c332b80;
}
@media (max-width: 1050px) {
  .shell {
    grid-template-columns: minmax(0, 1fr);
  }
  aside {
    display: none;
  }
}
</style>
