<script setup lang="ts">
import type { Problem } from '../api/types'
import { fieldText } from '../wording/fields'
import type { ErrorText } from '../wording/problems'
import NoticeBox from './NoticeBox.vue'

defineProps<{ failure: ErrorText | null; /** Problems without a field in this form. */ other: Problem[] }>()
</script>

<template>
  <NoticeBox v-if="failure" kind="problem" role="alert" :title="failure.title" :detail="`${failure.detail} Your changes are still here.`" />
  <NoticeBox v-if="other.length > 0" kind="problem" role="alert" title="This can’t be saved yet">
    <p v-for="p in other" :key="`${p.code} ${p.field}`">{{ p.field ? `“${p.field}”: ` : '' }}{{ fieldText(p.field ?? '', p) }}</p>
  </NoticeBox>
</template>
