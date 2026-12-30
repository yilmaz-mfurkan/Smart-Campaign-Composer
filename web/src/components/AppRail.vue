<script setup lang="ts">
import type { CampaignListItem } from '../api/types'
import { aiName, campaignStatus } from '../wording/names'
import AppIcon from './AppIcon.vue'
import DotWave from './DotWave.vue'
import type { ListState } from './shell'

defineProps<{ list: ListState; current?: string; llm?: string; link: (c: CampaignListItem) => string; inDrawer?: boolean }>()
const emit = defineEmits<{ hide: []; reload: [] }>()
</script>

<template>
  <div class="rail">
    <div class="brand">
      <svg viewBox="0 0 36 36" aria-hidden="true">
        <path fill="#ffe391" d="M1 10 17 1l17 9-16 10z" />
        <path fill="#aadcc3" d="M1 13 17 23v12L1 26z" />
        <path fill="#fffdf2" d="m20 23 14-9v12L20 35z" />
        <path fill="#ecb968" d="m1 10 8-4 8 5-8 4z" />
      </svg>
      Composer
      <button type="button" :aria-label="inDrawer ? 'Close campaign list' : 'Collapse campaign list'" @click="emit('hide')">
        <AppIcon :name="inDrawer ? 'close' : 'bar'" />
      </button>
    </div>
    <RouterLink class="new" to="/"><AppIcon name="plus" />New campaign</RouterLink>
    <h2 id="campaigns">Campaigns</h2>
    <nav aria-labelledby="campaigns">
      <div v-if="list.kind === 'loading'" class="placeholders" aria-hidden="true"><i /><i /><i /></div>
      <p v-else-if="list.kind === 'failed'">
        Campaigns could not be loaded.
        <button type="button" class="again" @click="emit('reload')">Try again</button>
      </p>
      <p v-else-if="list.items.length === 0">Your campaigns will appear here.</p>
      <ul v-else>
        <li v-for="c in list.items" :key="c.id">
          <RouterLink :to="link(c)" class="item" :aria-current="c.id === current ? 'page' : undefined" :title="c.title">
            <span class="title">{{ c.title }}</span>
            <span class="status"
              ><AppIcon :name="campaignStatus(c.status, c.unknown_count).icon" />{{ campaignStatus(c.status, c.unknown_count).label }}</span
            >
          </RouterLink>
        </li>
      </ul>
    </nav>
    <DotWave class="wave" />
    <div v-if="aiName(llm)" class="ai"><AppIcon name="spark" />{{ aiName(llm) }}</div>
  </div>
</template>

<style scoped>
.rail {
  display: flex;
  flex-direction: column;
  height: 100dvh;
  padding: 0 12px;
  background: var(--rail);
  color: var(--rail-text);
}
.rail :focus-visible {
  outline-color: var(--accent);
  outline-offset: 1px;
}
.brand {
  display: flex;
  align-items: center;
  gap: 9px;
  flex: none;
  min-height: 76px;
  padding: 0 6px;
  font-size: 21px;
  font-weight: 720;
  letter-spacing: -0.04em;
  color: #fff;
}
.brand > svg {
  width: 30px;
}
.brand button {
  margin-left: auto;
  display: grid;
  place-items: center;
  width: 34px;
  height: 34px;
  border: 0;
  border-radius: 8px;
  background: none;
  color: var(--rail-muted);
}
.brand button:hover {
  background: var(--rail-hover);
}
.new {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  margin: 0 5px 26px;
  min-height: 45px;
  border-radius: 9px;
  background: var(--accent);
  color: var(--on-accent);
  font-weight: 650;
  text-decoration: none;
  transition: background 0.16s;
}
.new:hover {
  background: var(--accent-hover);
}
h2 {
  margin: 0 12px 10px;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: 0;
  color: var(--rail-label);
}
nav {
  flex: 0 1 auto;
  min-height: 60px;
  overflow-y: auto;
}
nav p {
  padding: 0 12px;
  font-size: 14px;
  color: var(--rail-muted);
}
.again {
  border: 0;
  padding: 0;
  min-height: 24px;
  background: none;
  color: var(--accent-text);
  text-decoration: underline;
}
ul {
  display: grid;
  gap: 4px;
}
.item {
  position: relative;
  display: grid;
  gap: 5px;
  padding: 12px;
  border-radius: 9px;
  color: inherit;
  text-decoration: none;
  transition: background 0.16s;
}
.item:focus-visible {
  outline-offset: -3px;
}
.item:hover {
  background: var(--rail-hover);
}
.item[aria-current] {
  background: var(--rail-active);
}
.item[aria-current]::before {
  content: '';
  position: absolute;
  inset: 13px auto 13px 0;
  width: 3px;
  border-radius: 3px;
  background: var(--accent);
}
.title {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  font-weight: 580;
  line-height: 1.35;
}
.status {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--rail-muted);
}
[aria-current] .status {
  color: var(--accent-text);
}
.status svg {
  width: 14px;
  height: 14px;
}
.wave {
  flex: 0 10 auto;
  min-height: 0;
  width: auto;
  margin: auto -12px 0;
}
.ai {
  flex: none;
  display: flex;
  align-items: center;
  gap: 7px;
  margin: 0 5px;
  padding: 17px 0;
  border-top: 1px solid #ffffff27;
  font-size: 13px;
  color: var(--rail-muted);
}
.ai svg {
  width: 16px;
  color: var(--accent);
}
.placeholders {
  display: grid;
  gap: 10px;
  padding: 0 12px;
  /* A fast answer should not flicker. */
  animation: appear 0.2s 0.2s both;
}
.placeholders i {
  height: 40px;
  border-radius: 9px;
  background: #ffffff12;
}
@keyframes appear {
  from {
    opacity: 0;
  }
}
</style>
