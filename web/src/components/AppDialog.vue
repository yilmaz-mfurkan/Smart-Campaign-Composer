<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, useId } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps<{ title: string; /** Closing would lose something. */ dirty?: boolean; busy?: boolean }>()
const emit = defineEmits<{ close: [] }>()

const dialog = ref<HTMLDialogElement>()
const keep = ref<HTMLButtonElement>()
const asking = ref(false)
const titleId = useId()
const opener = document.activeElement

onMounted(() => {
  dialog.value?.showModal()
  focusFirst()
})
let leaving = false
onBeforeUnmount(() => {
  leaving = true
  dialog.value?.close()
  if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
})

function focusFirst() {
  const fields = 'input:checked, input:not([type="radio"]), textarea, select'
  const first = dialog.value?.querySelector<HTMLElement>(fields) ?? dialog.value?.querySelector<HTMLElement>('h2')
  first?.focus()
}

async function close() {
  if (props.busy) return
  if (!props.dirty) return emit('close')
  asking.value = true
  await nextTick()
  keep.value?.focus()
}

async function goOn() {
  asking.value = false
  await nextTick()
  focusFirst()
}

function ask() {
  if (asking.value) void goOn()
  else void close()
}
// Escape is handled as a key. A page can refuse the dialog's own cancel event only once
// after each click. The next one closes it, and unsaved text would be hidden without a
// question. This is for the other ways to close it, such as the back gesture of a phone.
function closedByBrowser() {
  if (leaving) return
  dialog.value?.showModal()
  ask()
}
</script>

<template>
  <dialog ref="dialog" :aria-labelledby="titleId" @keydown.esc.prevent="ask" @close="closedByBrowser">
    <header>
      <h2 :id="titleId" tabindex="-1">{{ title }}</h2>
      <button type="button" class="button quiet" aria-label="Close" @click="close"><AppIcon name="close" /></button>
    </header>
    <div class="content"><slot /></div>
    <footer v-if="asking">
      <strong>Discard your changes?</strong>
      <div class="row">
        <button ref="keep" type="button" class="button" @click="goOn">Keep editing</button>
        <button type="button" class="button discard" @click="emit('close')">Discard</button>
      </div>
    </footer>
    <footer v-else-if="$slots.actions"><slot name="actions" :close /></footer>
  </dialog>
</template>

<style scoped>
dialog {
  width: min(560px, 93vw);
  max-height: 89dvh;
  padding: 0;
  border: 0;
  border-radius: 18px;
  color: var(--ink);
  background: var(--surface);
  box-shadow: 0 15px 50px #0c332b40;
}
dialog[open] {
  display: flex;
  flex-direction: column;
}
dialog::backdrop {
  background: #0c332b80;
}
header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  padding: 18px 16px 12px 24px;
}
h2 {
  font-size: 23px;
  font-weight: 720;
  letter-spacing: -0.035em;
}
h2:focus {
  outline: none;
}
.content {
  overflow: auto;
  flex: 1;
  min-height: 0;
  display: grid;
  gap: 16px;
  padding: 4px 24px 20px;
}
footer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 24px;
  border-top: 1px solid var(--line);
}
footer > strong {
  margin-right: auto;
}
.discard {
  color: var(--problem);
  border-color: #d9a3ab;
}
@media (max-width: 680px) {
  header {
    padding: 14px 10px 8px 16px;
  }
  .content {
    padding-inline: 16px;
  }
  footer {
    padding: 12px 16px;
  }
}
</style>
