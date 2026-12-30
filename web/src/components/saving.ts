import { nextTick, ref, type Ref } from 'vue'
import { ApiError, isConflict } from '../api/error'
import type { Problem } from '../api/types'
import type { FieldProblems } from '../logic/audience'
import { errorText, type ErrorText } from '../wording/problems'

/**
 * Saves a form and brings every problem to its field. `keyOf` finds the field, and
 * what has none is shown above the form, so no problem gets lost.
 */
export function useSaving(
  root: Ref<HTMLElement | null>,
  keyOf: (field: string | undefined) => string | null,
  showsConflicts = true,
) {
  const busy = ref(false)
  const problems = ref<FieldProblems>({})
  const other = ref<Problem[]>([])
  const failure = ref<ErrorText | null>(null)

  async function show(found: FieldProblems) {
    problems.value = found
    await nextTick()
    root.value?.querySelector<HTMLElement>('[aria-invalid="true"], [data-problem]')?.focus()
  }
  async function place(list: Problem[]) {
    const found: FieldProblems = {}
    other.value = []
    for (const p of list) {
      const key = keyOf(p.field)
      if (key === null) other.value.push(p)
      else found[key] ??= p
    }
    await show(found)
  }

  /** Returns whether it was saved. */
  async function save(found: FieldProblems, request: () => Promise<void>): Promise<boolean> {
    if (busy.value) return false
    other.value = []
    failure.value = null
    await show(found)
    if (Object.keys(found).length > 0) return false
    busy.value = true
    try {
      await request()
      return true
    } catch (e) {
      busy.value = false
      if (e instanceof ApiError && e.problems.length > 0) await place(e.problems)
      else if (!isConflict(e) || !showsConflicts) failure.value = errorText(e) // or the dialog shows both versions
      return false
    } finally {
      busy.value = false
    }
  }
  return { busy, problems, other, failure, place, save }
}
