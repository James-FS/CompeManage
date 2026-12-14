import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import Home from './home.vue'
import api from '@/api'
import { useUserStore } from '@/stores/user'

vi.mock('@/stores/user', () => ({ useUserStore: vi.fn() }))
vi.mock('vue-router', () => ({ useRouter: () => ({}) }))
vi.mock('@/api', () => ({ default: {
  getCompetitionList: vi.fn(),
  getNoticeList: async () => ({ data: { list: [] } }),
  getPendingDeclares: async () => ({ data: { total: 2 } }),
} }))

afterEach(() => {
  vi.unstubAllGlobals()
  vi.clearAllMocks()
})

it.each(['student', 'school_admin'])('%s 首页统计和截止提醒共用一份赛事列表', async role => {
  vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} })
  useUserStore.mockReturnValue({ role })
  const detail = { comp_start_time: '2020-01-01', comp_end_time: '2099-01-01', reg_end_time: '2099-01-01' }
  api.getCompetitionList.mockImplementation(async params => ({
    data: params.status ? { total: 3 } : { list: [{ id: 1, comp_name: '测试赛', detail }] }
  }))
  const wrapper = mount(Home, { global: { stubs: {
    ElCard: { template: '<div><slot /></div>' }, ElIcon: true, ElEmpty: true, ElTag: true
  } } })
  await flushPromises()
  const counts = wrapper.findAll('.stat-val').map(node => node.text())
  const text = wrapper.text()
  wrapper.unmount()
  expect(api.getCompetitionList).toHaveBeenCalledTimes(2)
  expect(api.getCompetitionList).toHaveBeenCalledWith({ page: 1, page_size: 100 })
  expect(text).toContain('测试赛 - 报名截止')
  expect(counts).toEqual(['3', '1', role === 'student' ? '0' : '2'])
})
