<script setup>
import { ref, reactive, watch } from 'vue'
import { useRouter } from 'vue-router'
import { Search, Refresh, CircleCheck, CircleClose, Trophy, Filter } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { normalizeAwardProofAttachments } from '@/utils/fileAttachments'
import { readRequestFailure } from '@/utils/requestFeedback'
import api from '@/api/index.js'
import { passAfterReview } from './passAward'

const router = useRouter()
const awardList = ref([])
const total = ref(0)
const loading = ref(false)
const selectedRows = ref([])
let listRequest = 0

// --- 状态字典 ---
const statusMap = {
  0: { label: '待审核', type: 'warning' },
  1: { label: '已通过', type: 'success' },
  2: { label: '已驳回', type: 'danger' },
  3: { label: '已撤回', type: 'info' },
}

// 获奖等级字典
const levelMap = {
  国家级特等奖: { label: '国家级特等奖', color: '#f56c6c' },
  国家级一等奖: { label: '国家级一等奖', color: '#f56c6c' },
  国家级二等奖: { label: '国家级二等奖', color: '#f56c6c' },
  国家级三等奖: { label: '国家级三等奖', color: '#f56c6c' },
  省级特等奖: { label: '省级特等奖', color: '#e6a23c' },
  省级一等奖: { label: '省级一等奖', color: '#e6a23c' },
  省级二等奖: { label: '省级二等奖', color: '#e6a23c' },
  省级三等奖: { label: '省级三等奖', color: '#e6a23c' },
  校级特等奖: { label: '校级特等奖', color: '#409eff' },
  校级一等奖: { label: '校级一等奖', color: '#409eff' },
  校级二等奖: { label: '校级二等奖', color: '#409eff' },
}


// --- 筛选与搜索 ---
const auditListStateStorageKey = 'awardAuditListState'

function consumeSavedAuditListState() {
  const serialized = sessionStorage.getItem(auditListStateStorageKey)
  sessionStorage.removeItem(auditListStateStorageKey)
  return serialized ? JSON.parse(serialized) : null
}

const savedAuditListState = consumeSavedAuditListState()
const savedPage = Number.isInteger(savedAuditListState?.page) && savedAuditListState.page > 0
  ? savedAuditListState.page
  : 1
const allowedPageSizes = [10, 20, 30, 40, 50, 100]
const savedPageSize = allowedPageSizes.includes(savedAuditListState?.pageSize)
  ? savedAuditListState.pageSize
  : 10
const queryForm = reactive({
  page: savedPage,
  pageSize: savedPageSize,
  keyword: savedAuditListState?.keyword ?? '', // 学生姓名/学号
  status: savedAuditListState?.status ?? '', // 审核状态
  award_level: savedAuditListState?.award_level ?? '', // 获奖等级
  comp_name: savedAuditListState?.comp_name ?? '', // 赛事名称
})

function handleReset() {
  queryForm.keyword = ''
  queryForm.status = ''
  queryForm.award_level = ''
  queryForm.comp_name = ''
  ElMessage.info('筛选条件已重置')
  applyAwardFilters()
}

const handleSelectionChange = (val) => {
  selectedRows.value = val
}

const auditSource = ref('supplement')
const proofRow = ref(null)
const proofReason = ref('')
const reviewingProof = ref(false)
function changeAuditSource() {
  queryForm.status = ''
  selectedRows.value = []
  awardList.value = []
  applyAwardFilters()
}
async function reviewProof(status) {
  const row = proofRow.value
  const reason = proofReason.value.trim()
  if (status === 'rejected' && !reason) return ElMessage.warning('请填写驳回原因')
  reviewingProof.value = true
  try {
    const res = await api.auditAwardProofs(row.id, { status, reason, update_time: row.update_time })
    if (res.code !== 200) throw new Error(res.message)
    ElMessage.success(status === 'approved' ? '证明已通过并锁定' : '证明已驳回')
    proofRow.value = null
    await fetchAwardList()
  } catch (error) {
    const { status, detail } = readRequestFailure(error)
    const uncertain = !status || status === 408 || status >= 500
    ElMessage.error(uncertain ? '审核结果未确认，请核对最新状态' : detail || '审核失败')
    if (uncertain || status === 409) {
      proofRow.value = null
      await fetchAwardList()
    }
  } finally {
    reviewingProof.value = false
  }
}

// --- 批量操作 ---
const batchRejectDialogVisible = ref(false)
const batchRejectReason = ref('')

const handleBatchPass = async () => {
  if (selectedRows.value.length === 0) return ElMessage.info('请先勾选记录')

  const pendingItems = selectedRows.value.filter((item) => item.status === 0)
  if (pendingItems.length === 0) return ElMessage.warning('选中的记录中没有"待审核"项')

  ElMessageBox.confirm(`确定要批量通过选中的 ${pendingItems.length} 条待审核记录吗？`, '批量通过', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'success',
  }).then(async () => {
    loading.value = true
    try {
      const ids = pendingItems.map((item) => item.id)
      const res = await api.batchPassAwardAudit(ids, Object.fromEntries(pendingItems.map(item => [item.id, item.update_time])))
      if (res.code === 200) {
        ElMessage.success(`成功通过 ${pendingItems.length} 条记录`)
        selectedRows.value = []
        await fetchAwardList()
      }
    } catch (error) {
      console.error(error)
      if (!error.messageShown) ElMessage.error(error.message || '批量审核失败，请重试')
    } finally {
      loading.value = false
    }
  }).catch(() => {})
}

const openBatchRejectDialog = () => {
  if (selectedRows.value.length === 0) return ElMessage.warning('请先勾选记录')

  const pendingItems = selectedRows.value.filter((item) => item.status === 0)
  if (pendingItems.length === 0) return ElMessage.warning('选中的记录中没有"待审核"项')

  batchRejectReason.value = ''
  batchRejectDialogVisible.value = true
}

const handleBatchReject = async () => {
  if (!batchRejectReason.value.trim()) {
    return ElMessage.warning('请输入驳回原因')
  }

  const pendingItems = selectedRows.value.filter((item) => item.status === 0)
  loading.value = true

  try {
    const ids = pendingItems.map((item) => item.id)
    const res = await api.batchRejectAwardAudit(ids, batchRejectReason.value, Object.fromEntries(pendingItems.map(item => [item.id, item.update_time])))
    if (res.code === 200) {
      ElMessage.success(`成功驳回 ${pendingItems.length} 条记录`)
      batchRejectDialogVisible.value = false
      selectedRows.value = []
      await fetchAwardList()
    }
  } catch (error) {
    console.error(error)
    if (!error.messageShown) ElMessage.error(error.message || '批量审核失败，请重试')
  } finally {
    loading.value = false
  }
}

// --- 快速操作 ---
const handleQuickPass = (row) => {
  ElMessageBox.confirm(`确认直接通过 [${row.student_name}] 的获奖申报吗？`, '快捷审核', {
    confirmButtonText: '确定通过',
    cancelButtonText: '取消',
    type: 'success',
  }).then(async () => {
    try {
      const res = await passAfterReview(row.id, row.update_time)
      if (res.code === 200) {
        row.status = 1
        ElMessage.success('审核已通过')
      }
    } catch (e) {
      if (e !== 'cancel' && e !== 'close') ElMessage.error(readRequestFailure(e).detail || e.message || '审核失败，请重试')
    }
  }).catch(() => {})
}

// 2026-12-09：已审核通过的学生申报可撤回审核（驳回），退回申报人修改后重新提交。
// 需要审核的只有学生端申报，导入记录走获奖名单页的编辑与删除。
const handleRevoke = (row) => {
  ElMessageBox.prompt(
    `撤回 [${row.student_name}] 的审核后，记录将退回申报人修改，并从导出名单和统计中移除。请填写驳回原因。`,
    '撤回审核',
    {
      confirmButtonText: '确认撤回',
      cancelButtonText: '取消',
      type: 'warning',
      inputType: 'textarea',
      inputPlaceholder: '请填写驳回原因（必填）',
      inputValidator: value => (String(value || '').trim() ? true : '请填写驳回原因'),
    }
  ).then(async ({ value }) => {
    try {
      const res = await api.revokeAwardAudit(row.id, String(value || '').trim())
      if (res.code === 200) {
        ElMessage.success('已撤回审核，申报人可修改后重新提交')
        await fetchAwardList()
      }
    } catch (e) {
      if (!e.messageShown) ElMessage.error(e.message || '撤回失败，请重试')
    }
  }).catch(() => {})
}

// --- 详情页跳转 ---
function navigateToDetail(row) {
  sessionStorage.setItem(auditListStateStorageKey, JSON.stringify({ ...queryForm }))
  router.push(`/award/audit/detail/${row.id}`)
}

// --- 数据获取 ---
async function fetchAwardList() {
  const request = ++listRequest
  loading.value = true
  try {
    const params = {
      source: auditSource.value,
      page: queryForm.page,
      page_size: queryForm.pageSize,
      keyword: queryForm.keyword,
      status: queryForm.status,
      award_level: queryForm.award_level,
      comp_name: queryForm.comp_name,
    }
    const res = await api.getAwardAuditList(params)
    if (request !== listRequest) return
    if (res.code === 200) {
      awardList.value = res.data.list || []
      total.value = res.data.total || 0
      const lastPage = Math.max(1, Math.ceil(total.value / queryForm.pageSize))
      if (queryForm.page > lastPage) queryForm.page = lastPage
    }
  } catch (err) {
    if (request === listRequest && !err.messageShown) ElMessage.error(err.message || '获取申报列表失败')
  } finally {
    if (request === listRequest) loading.value = false
  }
}

function applyAwardFilters() {
  if (queryForm.page === 1) fetchAwardList()
  else queryForm.page = 1
}

watch(() => queryForm.pageSize, () => { queryForm.page = 1 }, { flush: 'sync' })
watch([() => queryForm.page, () => queryForm.pageSize], fetchAwardList, { immediate: true })
</script>

<template>
  <div class="list-container">
    <el-radio-group v-model="auditSource" @change="changeAuditSource">
      <el-radio-button value="supplement">学生申报</el-radio-button>
      <el-radio-button value="proof">导入获奖证明</el-radio-button>
    </el-radio-group>
    <!-- 筛选卡片 -->
    <div class="filter-card">
      <el-form :inline="true" :model="queryForm" class="filter-form">
        <el-form-item label="赛事名称">
          <el-input v-model="queryForm.comp_name" placeholder="请输入赛事名称" style="width: 200px" clearable
            @keyup.enter="applyAwardFilters" @clear="applyAwardFilters" />
        </el-form-item>

        <el-form-item label="学生姓名">
          <el-input v-model="queryForm.keyword" placeholder="请输入姓名或学号" style="width: 180px" clearable
            @keyup.enter="applyAwardFilters" @clear="applyAwardFilters" />
        </el-form-item>

        <el-form-item label="获奖等级">
          <el-select v-model="queryForm.award_level" placeholder="全部等级" style="width: 140px" clearable @change="applyAwardFilters">
            <el-option label="国家级特等奖" value="国家级特等奖" />
            <el-option label="国家级一等奖" value="国家级一等奖" />
            <el-option label="国家级二等奖" value="国家级二等奖" />
            <el-option label="国家级三等奖" value="国家级三等奖" />
            <el-option label="省级特等奖" value="省级特等奖" />
            <el-option label="省级一等奖" value="省级一等奖" />
            <el-option label="省级二等奖" value="省级二等奖" />
            <el-option label="省级三等奖" value="省级三等奖" />
            <el-option label="校级特等奖" value="校级特等奖" />
            <el-option label="校级一等奖" value="校级一等奖" />
            <el-option label="校级二等奖" value="校级二等奖" />
          </el-select>
        </el-form-item>

        <el-form-item label="审核状态">
          <el-select v-model="queryForm.status" placeholder="全部状态" style="width: 120px" clearable @change="applyAwardFilters">
            <el-option label="待审核" :value="0" />
            <el-option label="已通过" :value="1" />
            <el-option label="已驳回" :value="2" />
            <el-option v-if="auditSource === 'supplement'" label="已撤回" :value="3" />
          </el-select>
        </el-form-item>

        <el-form-item class="filter-actions">
          <el-button type="primary" class="search-btn" :icon="Search" @click="applyAwardFilters">
            搜索
          </el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <!-- 表格容器 -->
    <div class="table-container">
      <!-- 操作栏 -->
      <div v-if="auditSource === 'supplement'" class="action-bar">
        <div class="left-actions">
          <el-button type="success" plain :icon="CircleCheck" @click="handleBatchPass">
            批量通过
          </el-button>
          <el-button type="danger" plain :icon="CircleClose" @click="openBatchRejectDialog">
            批量驳回
          </el-button>
        </div>
        <div class="right-info">
          已选 <span class="num">{{ selectedRows.length }}</span> 项
        </div>
      </div>
      <el-table
        :data="awardList"
        v-loading="loading"
        stripe
        style="width: 100%;flex: 1;"
        @selection-change="handleSelectionChange"
      >
        <el-table-column v-if="auditSource === 'supplement'" type="selection" width="40" />

        <el-table-column label="学生信息" min-width="100" align="center" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="student-cell">
              <span class="name">{{ row.student_name }}</span>
              <span class="stu-id">{{ row.student_id }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="赛事名称" min-width="240" align="center" show-overflow-tooltip>
          <template #default="{ row }">
            <span class="comp-text">{{ row.comp_name }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="auditSource === 'proof'" prop="project_name" label="项目名称" min-width="140" show-overflow-tooltip />
        <el-table-column prop="track" label="赛道名称" min-width="130" align="center" show-overflow-tooltip />
        <el-table-column label="获奖等级" width="140" align="center">
          <template #default="{ row }">
            <el-tag :style="{
              borderColor: levelMap[row.award_level]?.color,
              color: levelMap[row.award_level]?.color,
            }" effect="plain" size="small">
              {{ row.award_level }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="获奖日期" width="140" align="center">
          <template #default="{ row }">
            {{ row.award_date }}
          </template>
        </el-table-column>

        <el-table-column prop="submit_time" :label="auditSource === 'proof' ? '更新时间' : '申报时间'" width="150" sortable align="center" />

        <el-table-column label="状态" width="100" align="center">
          <template #default="{ row }">
            <div class="status-dot-wrapper">
              <span class="status-dot" :class="'status-' + row.status"></span>
              <span>{{ statusMap[row.status]?.label || '未知' }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="操作" width="220" align="center" fixed="right">
          <template #default="{ row }">
            <el-button v-if="auditSource === 'proof'" link type="primary" @click="proofRow = row; proofReason = ''">
              {{ row.status === 0 ? '审核证明' : '查看证明' }}
            </el-button>
            <template v-else>
            <el-button link class="btn-detail" @click="navigateToDetail(row)"> 详情 </el-button>
            <el-button v-if="row.status === 0" link class="btn-pass" @click="handleQuickPass(row)">
              通过
            </el-button>
            <el-button v-if="row.status === 1" link class="btn-revoke" @click="handleRevoke(row)">
              撤回审核
            </el-button>
            </template>
          </template>
        </el-table-column>

        <template #empty>
          <el-empty description="暂无数据" />
        </template>
      </el-table>

      <!-- 分页 -->
      <div class="pagination-bar">
        <el-pagination background layout="total, sizes, prev, pager, next, jumper" :total="total"
          v-model:current-page="queryForm.page" v-model:page-size="queryForm.pageSize" />
      </div>
    </div>

    <el-dialog :model-value="!!proofRow" title="获奖证明" width="min(520px, 94vw)" :show-close="!reviewingProof"
      :close-on-click-modal="false" :close-on-press-escape="!reviewingProof" @close="proofRow = null">
      <template v-if="proofRow">
        <strong>{{ proofRow.comp_name }} · {{ proofRow.project_name }} · {{ proofRow.award_level }}</strong>
        <p v-for="file in normalizeAwardProofAttachments(proofRow.proof_urls)" :key="file.url">
          <el-button link type="primary" @click="api.openAttachment(file.url, false, file.name)">{{ file.name }}</el-button>
        </p>
        <p v-if="proofRow.proof_reject_reason">驳回原因：{{ proofRow.proof_reject_reason }}</p>
        <template v-if="proofRow.status === 0">
          <p>通过后学生不能再修改证明。驳回证明不影响获奖统计。</p>
          <el-input v-model="proofReason" type="textarea" maxlength="200" show-word-limit placeholder="驳回时请填写原因" />
        </template>
      </template>
      <template #footer v-if="proofRow?.status === 0">
        <el-button type="danger" plain :disabled="reviewingProof" @click="reviewProof('rejected')">驳回证明</el-button>
        <el-button type="primary" :loading="reviewingProof" @click="reviewProof('approved')">通过并锁定</el-button>
      </template>
    </el-dialog>

    <!-- 批量驳回弹窗 -->
    <el-dialog v-model="batchRejectDialogVisible" title="批量驳回获奖申报" width="400px" align-center>
      <div style="margin-bottom: 12px; color: #606266; font-size: 14px">
        即将驳回
        <span style="color: #f56c6c; font-weight: bold">
          {{selectedRows.filter((i) => i.status === 0).length}}
        </span>
        条待审核记录
      </div>

      <el-input v-model="batchRejectReason" type="textarea" :rows="4" placeholder="请输入驳回原因（必填）" />

      <template #footer>
        <el-button @click="batchRejectDialogVisible = false">取消</el-button>
        <el-button type="danger" @click="handleBatchReject" :loading="loading">
          确认驳回
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped lang="scss">
:root {
  --primary-dark: #08979c;
}

.list-container {
  min-height: calc(100vh - 110px);
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  background-color: #f0f2f5;
  padding: var(--container-padding);
  gap: 12px;
}

.action-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 4px;
  padding: 0;

  .right-info {
    color: #909399;
    font-size: 13px;

    .num {
      color: var(--primary-color);
      font-weight: bold;
      margin: 0 2px;
    }
  }
}

.table-container {
  flex: 1;
  background: #fff;
  padding: var(--item-padding);
  border-radius: var(--card-radius);
  display: flex;
  flex-direction: column;
  box-shadow: var(--card-shadow);
}

.student-cell {
  display: flex;
  flex-direction: column;
  line-height: 1.4;

  .name {
    font-weight: 500;
    color: var(--text-primary);
  }

  .stu-id {
    font-size: 12px;
    color: #909399;
  }
}

.comp-text {
  font-weight: 500;
  color: var(--text-primary);
}

.status-dot-wrapper {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  font-size: 13px;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;

  &.status-0 {
    background-color: #faad14;
  }

  &.status-1 {
    background-color: #52c41a;
  }

  &.status-2 {
    background-color: #ff4d4f;
  }

  &.status-3 {
    background-color: var(--el-color-info);
  }
}

.btn-detail {
  color: #606266;

  &:hover {
    color: var(--primary-color);
  }
}

.btn-pass {
  color: var(--primary-color);
  font-weight: 500;

  &:hover {
    color: #08979c;
  }
}

.pagination-bar {
  flex-shrink: 0;
  margin-top: 16px;
  display: flex;
  justify-content: center;
}
</style>
