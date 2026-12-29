import { ElMessageBox } from 'element-plus'
import api from '@/api'
import { readRequestFailure } from '@/utils/requestFeedback'

// 只有审核人核实为不同事项后，才携带本次冲突标识再次提交。
export async function passAfterReview(id, version) {
  try {
    return await api.passAwardAudit(id, version)
  } catch (error) {
    const { errorType, detail } = readRequestFailure(error)
    if (errorType !== 'award_duplicate') throw error
    await ElMessageBox.confirm(detail, '发现疑似重复获奖', {
      type: 'warning',
      confirmButtonText: '已核实为不同获奖，继续通过',
      cancelButtonText: '暂不通过',
      autofocus: false
    })
    return api.passAwardAudit(id, version, error.response.data.data.token)
  }
}
