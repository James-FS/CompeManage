import { h } from 'vue'
import { ElMessageBox } from 'element-plus'
import AwardComparison from './AwardComparison.vue'
import api from '@/api'
import { readRequestFailure } from '@/utils/requestFeedback'

export function passAfterReview(id, version) {
  return submitAfterReview(token => api.passAwardAudit(id, version, token), '通过')
}

// 只有核实为不同事项后，才携带本次冲突标识再次提交。
export async function submitAfterReview(submit, action) {
  try {
    return await submit()
  } catch (error) {
    const { errorType, detail } = readRequestFailure(error)
    if (errorType !== 'award_duplicate') throw error
    const { records, token } = error.response.data.data
    const comparison = records?.length ? h('div', { style: { maxHeight: '56vh', overflowY: 'auto' } }, [
      h('p', detail),
      ...records.map((award, i) => h('div', { style: { marginTop: '12px' } }, [
        h('strong', `${i ? '已有' : '本次'} #${award.id} · ${award.project_name} · ${award.award_level} · ${award.award_time.slice(0, 10)}`),
        h(AwardComparison, { award, current: i ? records[0].members : undefined }),
      ])),
    ]) : detail
    await ElMessageBox.confirm(comparison, '发现疑似重复获奖', {
      type: 'warning',
      confirmButtonText: `已核实为不同获奖，继续${action}`,
      cancelButtonText: `暂不${action}`,
      autofocus: false
    })
    return submit(token)
  }
}
