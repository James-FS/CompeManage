import { computed, onMounted, onUnmounted, ref } from 'vue'
import { get } from '@/utils/request'

export const awardWindowEndpoint = '/api/award/student/window'
export const beijingTime = seconds => new Date((seconds + 8 * 3600) * 1000).toISOString().slice(0, 19).replace('T', ' ')

export function useSubmissionWindow(endpoint) {
  const period = ref(null)
  const state = ref('loading')
  const allowed = computed(() => ['open', 'unrestricted'].includes(state.value))
  let timer
  let sequence = 0
  let syncedAt

  function tick() {
    const item = period.value
    if (!item || item.status === 'unrestricted') return
    const now = item.now + (Date.now() - syncedAt) / 1000
    state.value = now < item.start ? 'upcoming' : now < item.end ? 'open' : 'closed'
  }

  async function refresh() {
    const id = ++sequence
    try {
      const { data } = await get(endpoint, {}, { handleErrorLocally: true })
      if (sequence !== id) return
      syncedAt = Date.now()
      period.value = data
      state.value = data.status
      tick()
    } catch {
      if (sequence !== id) return
      period.value = null
      state.value = 'error'
    }
  }

  onMounted(() => {
    refresh()
    timer = setInterval(tick, 1000)
    window.addEventListener('focus', refresh)
  })
  onUnmounted(() => {
    clearInterval(timer)
    window.removeEventListener('focus', refresh)
  })
  return { period, state, allowed, refresh }
}
