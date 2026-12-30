import { onScopeDispose, ref, watch, type Ref } from 'vue'

/** True once something has been true for a while, so that short moments do not flicker. */
export function useLasting(value: () => boolean, ms: number): Ref<boolean> {
  const lasting = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  watch(
    value,
    (now) => {
      clearTimeout(timer)
      if (now) timer = setTimeout(() => (lasting.value = true), ms)
      else lasting.value = false
    },
    { immediate: true },
  )
  onScopeDispose(() => clearTimeout(timer))
  return lasting
}
