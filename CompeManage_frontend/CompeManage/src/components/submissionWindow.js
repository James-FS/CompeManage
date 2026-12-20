import { computed, onMounted, onUnmounted, ref } from 'vue'
import { get } from '@/utils/request'

export const awardWindowEndpoint = '/api/award/student/window'

export function useSubmissionWindow(endpoint) {
  const state = ref('loading')
  const allowed = computed(() => state.value === 'open')
  let sequence = 0

  async function refresh() {
    const id = ++sequence
    try {
      const { data } = await get(endpoint, {}, { handleErrorLocally: true })
      if (sequence !== id) return
      state.value = typeof data?.open !== 'boolean' ? 'error' : data.open ? 'open' : 'closed'
    } catch {
      if (sequence === id) state.value = 'error'
    }
  }

  onMounted(() => {
    refresh()
    window.addEventListener('focus', refresh)
  })
  onUnmounted(() => window.removeEventListener('focus', refresh))
  return { state, allowed, refresh }
}
