<script setup lang="ts">
import { onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import type { CampaignListItem } from './api/types'
import AppShell from './components/AppShell.vue'
import { config, list, loadConfig, loadList, watchList } from './pages/state'

const route = useRoute()
const link = (c: CampaignListItem) => `/campaigns/${c.id}`

if (!location.pathname.startsWith('/dev')) {
  void loadConfig()
  void loadList()
}
onBeforeUnmount(watchList())
</script>

<template>
  <RouterView v-if="route.meta.ownShell" />
  <AppShell v-else :list :link :current="route.params.id?.toString()" :llm="config?.llm" @reload="loadList">
    <RouterView />
  </AppShell>
</template>
