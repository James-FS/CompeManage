<script setup>
import { ref, computed, onMounted, watch, nextTick } from 'vue'
import { useRoute } from 'vue-router'
import { Download, Delete, Plus, CircleCheck } from '@element-plus/icons-vue'
import { ElMessage, ElDialog, ElMessageBox } from 'element-plus'
import * as XLSX from 'xlsx'
import { saveAs } from 'file-saver'
import api from '@/api'
import { post } from '@/utils/request'
import FileUploadField from '@/components/FileUploadField.vue'
import AwardComparison from './AwardComparison.vue'
import RequestIssue from '@/components/RequestIssue.vue'
import { importFilePolicies } from '@/config/fileUploadPolicies'
import { awardParticipationOptions } from '@/config/awardOptions'
import { readRequestFailure, submissionFeedback } from '@/utils/requestFeedback'
const route = useRoute()
const importPolicy = importFilePolicies.awardImport
const isUnified = computed(() => route.name === 'AwardUnifiedImport')
const compID = computed(() => route.params.id)
const previewValidated = ref(false)
const validationIssue = ref(null)
const importIssue = ref(null)
let draftVersion = 0
let detailOpenedVersion = 0
const onlyErrors = ref(false)
const detailVisible = ref(false)
const detailKeys = ref(null)
const detailProblemKeys = ref(new Set())
const detailName = ref('全部赛事')
const detailCompetitionID = ref(null)
const summaryPage = ref(1)
const summarySize = ref(20)
const requireRegistration = ref(false)
const importYear = ref(Number(new Intl.DateTimeFormat('en', { timeZone: 'Asia/Hong_Kong', year: 'numeric' }).format(new Date())))
const competitionName = ref('')
const loading = ref(false)
const loadingText = ref('')
const tableData = ref([])
const fileName = ref('')
const advisorDialogVisible = ref(false)
const advisorLoading = ref(false)
const advisorCandidates = ref([])
const advisorSearch = ref('')
const advisorPage = ref(1)
const advisorPageSize = ref(10)
const advisorTotal = ref(0)
const activeAdvisorRow = ref(null)
const advisorNameMap = ref({})
const advisorLookupPending = ref(false)
const advisorLookupFailed = ref(false)
let advisorSearchTimer = null
let advisorRequestId = 0
const validationErrors = computed(() => tableData.value.filter(row => row.error))
const validationErrorCount = computed(() => validationErrors.value.length)
const validationDialogVisible = ref(false)
const validationReport = ref([])
const validationStage = ref('local')
const validationSourceFile = ref('')
const validationStats = ref({ success: 0, existing: 0 })
const reportPage = ref(1)
const reportPageSize = ref(50)
const reportErrors = computed(() => validationReport.value.filter(row => row.error))
const reportPageRows = computed(() => reportErrors.value.slice((reportPage.value - 1) * reportPageSize.value, reportPage.value * reportPageSize.value))
const saveValidationReport = (stage, rows = tableData.value, counts = {}) => {
  validationReport.value = rows.map((row, index) => ({ ...row, sequence: row.sequence ?? index + 1 }))
  validationStats.value = { success: counts.success_count || 0, existing: counts.existing_count || 0 }
  validationStage.value = stage
  validationSourceFile.value = fileName.value
  reportPage.value = 1
}
const validationSummary = computed(() => validationStage.value === 'server'
  ? `本次导入 ${validationReport.value.length} 行，其中 ${reportErrors.value.length} 行校验失败，${validationStats.value.success} 行成功导入${validationStats.value.existing ? `，${validationStats.value.existing} 行已存在或重复，已跳过` : ''}。`
  : `本次${validationStage.value === 'preview' ? '校验' : '读取'} ${validationReport.value.length} 行，其中 ${reportErrors.value.length} 行${validationStage.value === 'preview' ? '' : '基础'}校验失败，尚未提交导入。`)
const openValidationReport = () => {
  if (isUnified.value) { openDetails(null, true); return }
  reportPage.value = 1
  validationDialogVisible.value = true
}
watch(reportPageSize, () => { reportPage.value = 1 })
const currentPage = ref(1)
const pageSize = ref(50)
const sourceCompetitionKey = row => JSON.stringify([row.comp_name || ''])
const competitionKey = row => row.match_status === 'matched' ? `id:${row.comp_id}` : sourceCompetitionKey(row)
const filteredRows = computed(() => tableData.value.filter(row =>
  (!isUnified.value || !detailKeys.value || detailKeys.value.has(row._rowKey)) && (!onlyErrors.value || row.error || (isUnified.value && detailProblemKeys.value.has(row._rowKey)))))
const pageRows = computed(() => filteredRows.value.slice((currentPage.value - 1) * pageSize.value, currentPage.value * pageSize.value))
let nextRowKey = 0
const studentProfileFields = ['name', 'college', 'major']
const teamMemberCount = rows => rows.reduce((total, row) => total + row.member_student_ids.split(/[,，、]/).filter(value => value.trim()).length, 0)
const newImportRowKey = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), value => value.toString(16).padStart(2, '0')).join('')
const identifyRows = rows => rows.map(row => ({ ...row, _rowKey: ++nextRowKey }))
const pendingRows = computed(() => tableData.value.filter(row => !['imported', 'existing'].includes(row.import_status)))
const markRowChanged = (row, key) => {
  draftVersion++
  previewValidated.value = false
  row.error = ''
  row.existing = false
  row.duplicate = false
  if (row.import_status === 'imported' || row.import_status === 'existing') row.import_row_key = newImportRowKey()
  row.import_status = ''
  delete row.split_group
  delete row.overlap_group
  delete row.separate_group
  row.duplicate_decision = ''
  delete row.merge_award_id
  delete row.merge_version
  row.duplicate_award_ids = []
  row.possible_duplicates = []
  if (isUnified.value && key === 'comp_name') {
    delete row.comp_id
    delete row.competition
    delete row.candidates
    delete row.match_status
    }
}
const changeStudentNumber = row => {
  markRowChanged(row)
  row.team_members = []
  row.student_error = ''
}
const previewStudent = async row => {
  const studentID = row.member_student_ids.trim()
  const { comp_id, comp_name } = row
  if (!studentID || (isUnified.value && !comp_name)) return
  const isCurrentRow = () => tableData.value.includes(row) && row.member_student_ids.trim() === studentID
    && row.comp_id === comp_id && row.comp_name === comp_name
  try {
    const input = [{ member_student_ids: studentID, comp_id, comp_name }]
    const res = isUnified.value ? await api.previewUnifiedAwards(input) : await api.previewAwardImport(compID.value, input)
    if (!isCurrentRow()) return
    const [student] = res.data.rows
    row.team_members = student.team_members || []
    row.student_error = student.student_error || (isUnified.value && student.match_status !== 'matched' ? student.error : '')
  } catch (error) {
    if (isCurrentRow() && error.code !== 'ERR_CANCELED') row.student_error = errorMessage(error)
  }
}
const mergeCount = computed(() => pendingRows.value.filter(row => !row.error && !row.existing && row.duplicate_decision === 'merge').length)
const readyCount = computed(() => pendingRows.value.filter(row => !row.error && !row.existing && !row.duplicate && row.match_status === 'matched').length)
const processableCount = computed(() => pendingRows.value.filter(row => !row.error && row.match_status === 'matched').length)
const competitionSummaries = computed(() => {
  const groups = new Map()
  for (const row of tableData.value) {
    const key = competitionKey(row)
    if (!groups.has(key)) groups.set(key, { key, comp_name: row.comp_name, comp_id: row.match_status === 'matched' ? row.comp_id : null, comp_year: row.comp_year, comp_code: row.competition?.comp_code || row.comp_code, match_status: row.match_status, candidates: row.candidates || [], total: 0, ready: 0, success: 0, existing: 0, failed: 0 })
    const group = groups.get(key)
    group.total++
    if (row.error) group.failed++
    else if (row.import_status === 'imported') group.success++
    else if (row.import_status === 'existing' || row.existing || row.duplicate) group.existing++
    else if (row.match_status === 'matched' && previewValidated.value) group.ready++
  }
  return [...groups.values()]
})
const summaryRows = computed(() => competitionSummaries.value.slice((summaryPage.value - 1) * summarySize.value, summaryPage.value * summarySize.value))
watch([() => competitionSummaries.value.length, summarySize], () => {
  summaryPage.value = Math.max(1, Math.min(summaryPage.value, Math.ceil(competitionSummaries.value.length / summarySize.value)))
})
const openDetails = (group = null, errors = false) => {
  detailKeys.value = group ? new Set(tableData.value.filter(row => competitionKey(row) === group.key).map(row => row._rowKey)) : null
  detailName.value = group?.comp_name || '全部赛事'
  detailCompetitionID.value = group?.comp_id ?? null
  detailProblemKeys.value = new Set(tableData.value.filter(row => row.error && (!detailKeys.value || detailKeys.value.has(row._rowKey))).map(row => row._rowKey))
  onlyErrors.value = errors
  currentPage.value = 1
  detailOpenedVersion = draftVersion
  detailVisible.value = true
}
const closeDetails = () => { detailVisible.value = false; advisorDialogVisible.value = false }
watch(detailVisible, (visible, wasVisible) => {
  if (!visible && wasVisible) {
    advisorDialogVisible.value = false
    if (isUnified.value && draftVersion !== detailOpenedVersion && !previewValidated.value && !loading.value) void previewImport()
  }
})
const duplicateCount = computed(() => tableData.value.filter(row => !row.error && (row.existing || row.duplicate || row.import_status === 'existing')).length)
const pendingDuplicateCount = computed(() => pendingRows.value.filter(row => !row.error && (row.existing || row.duplicate)).length)
const unifiedImportButtonText = computed(() => {
  if (!tableData.value.length) return fileName.value ? '文件中没有可导入的数据' : '请先上传 Excel 文件'
  if (!pendingRows.value.length) return '本批数据已处理完成'
  if (!previewValidated.value) return validationIssue.value ? '校验失败，请重试' : '请先匹配赛事并校验'
  if (mergeCount.value) return `确认导入 ${readyCount.value} 行（含合并 ${mergeCount.value} 行）`
  if (readyCount.value > 0) return `导入可新增的 ${readyCount.value} 行`
  if (pendingDuplicateCount.value > 0) return `确认跳过 ${pendingDuplicateCount.value} 条重复记录`
  return '暂无可导入数据'
})
const canSubmitUnifiedImport = computed(() => !loading.value
  && previewValidated.value
  && pendingRows.value.length > 0
  && processableCount.value > 0
  && (readyCount.value > 0 || pendingDuplicateCount.value > 0))
const chooseCompetition = (group, id) => {
  const selected = group.candidates.find(comp => comp.id === id)
  if (!selected) return
  for (const row of pendingRows.value) {
    if (competitionKey(row) !== group.key) continue
    row.comp_name = selected.comp_name
    row.comp_id = selected.id
    delete row.match_status
    delete row.competition
    delete row.candidates
    markRowChanged(row)
  }
  void previewImport()
}
const importState = row => {
  if (row.import_status === 'imported') return { label: row.duplicate_decision === 'merge' ? '合并成功' : '导入成功', type: 'success' }
  if (row.import_status === 'existing') return { label: row.duplicate ? '重复，已跳过' : '已存在，已跳过', type: 'info' }
  if (row.import_status === 'failed') return { label: '导入失败', type: 'danger' }
  if (isUnified.value && previewValidated.value && !row.error) {
    if (row.existing || row.duplicate) return { label: '重复，将跳过', type: 'info' }
    return { label: '可导入', type: 'success' }
  }
  return { label: row.error ? '待修正' : '待导入', type: row.error ? 'warning' : 'info' }
}
const mergeImportResults = (rows, submitted) => {
  const positions = new Map(tableData.value.map((row, index) => [row._rowKey, index + 1]))
  const resultRows = rows.map((row, index) => ({
    ...row,
    participation_type: row.import_status === 'imported' ? row.participation_type : submitted[index].participation_type,
    _rowKey: submitted[index]._rowKey,
    sequence: positions.get(submitted[index]._rowKey),
  }))
  const updates = new Map(resultRows.map(row => [row._rowKey, row]))
  tableData.value = tableData.value.map(row => updates.get(row._rowKey) || row)
  return resultRows
}
watch([() => filteredRows.value.length, pageSize], () => {
  currentPage.value = Math.max(1, Math.min(currentPage.value, Math.ceil(filteredRows.value.length / pageSize.value)))
})
const removeRow = row => {
  draftVersion++
  const index = tableData.value.findIndex(item => item._rowKey === row._rowKey)
  if (index >= 0) tableData.value.splice(index, 1)
  previewValidated.value = false
}
const showErrorRow = row => {
  onlyErrors.value = false
  const index = tableData.value.findIndex(item => item._rowKey === row._rowKey)
  if (index >= 0) currentPage.value = Math.floor(index / pageSize.value) + 1
}
const locateReportRow = row => {
  if (!tableData.value.some(item => item._rowKey === row._rowKey)) {
    ElMessage.info('该行已从预览中删除，请重新提交以更新校验结果')
    return
  }
  showErrorRow(row)
  validationDialogVisible.value = false
}
const clearRows = () => {
  draftVersion++
  validationIssue.value = null
  importIssue.value = null
  closeDetails()
  detailKeys.value = null
  summaryPage.value = 1
  tableData.value = []
  fileName.value = ''
  currentPage.value = 1
  validationReport.value = []
  validationDialogVisible.value = false
  previewValidated.value = false
  onlyErrors.value = false
}
const baseColumns = [
  { key: 'member_student_ids', label: '成员学号', width: 220 },
  { key: 'participation_type', label: '团体或个人赛', width: 145, optional: true },
  { key: 'name', label: '学生姓名', width: 120, optional: true },
  { key: 'college', label: '所属单位', width: 220, optional: true },
  { key: 'major', label: '所在专业', width: 200, optional: true },
  { key: 'project_name', label: '参赛项目名称', width: 230 },
  { key: 'track', label: '赛道名称', width: 160, optional: true },
  { key: 'award_month', label: '获奖时间', excelHeader: '获奖时间（年/月）', width: 140 },
  { key: 'award_category', label: '获奖类别', width: 130 },
  { key: 'award_name', label: '获奖等级', width: 140 },
  { key: 'remark', label: '备注', width: 140 },
]
const columns = computed(() => isUnified.value ? [
  { key: 'comp_name', label: '赛事名称', width: 260 },
  ...baseColumns,
] : baseColumns)
const categories = ['校级', '校赛', '省级', '省部级', '国家级', '国际级']
const awardLevels = ['特等奖', '一等奖', '二等奖', '三等奖', '金奖', '银奖', '铜奖', '冠军', '亚军', '季军']
const advisorRoleLabels = {
  teacher: '教师',
  competition_manager: '赛事负责人',
  expert: '专家',
  college_admin: '院负责人',
  school_admin: '校负责人',
  operations: '运维',
}
const splitAdvisorUsernames = value => String(value || '').split(/[\s,，、;；|]+/).filter(Boolean)
const selectedAdvisorsForRow = row => splitAdvisorUsernames(row.advisor_usernames).map(username => ({
  username,
  name: advisorNameMap.value[username]?.name || '',
}))
const loadAdvisorNameCache = async rows => {
  const usernames = [...new Set(rows.flatMap(row => splitAdvisorUsernames(row.advisor_usernames)))].filter(username => !advisorNameMap.value[username])
  if (!usernames.length) return
  const started = performance.now()
  const batches = []
  for (let index = 0; index < usernames.length; index += 500) batches.push(usernames.slice(index, index + 500))
  advisorLookupPending.value = true
  advisorLookupFailed.value = false
  const resolved = {}
  let failed = false
  const worker = async () => {
    while (batches.length) {
      const batch = batches.shift()
      try {
        const res = await api.lookupAwardAdvisors(batch)
        for (const user of res.data?.list || []) resolved[user.username] = user
      } catch {
        failed = true
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(2, batches.length) }, worker))
  advisorNameMap.value = Object.assign(advisorNameMap.value, resolved)
  advisorLookupFailed.value = failed
  advisorLookupPending.value = false
  console.info('[award-import] advisor lookup', { count: usernames.length, duration_ms: Math.round(performance.now() - started), failed })
}
const advisorDisplayName = advisor => advisor.name
  ? `${advisor.name}（${advisor.username}）`
  : advisor.username
const advisorRoleLabel = roleCode => advisorRoleLabels[roleCode] || '教师'
const isAdvisorSelected = user => splitAdvisorUsernames(activeAdvisorRow.value?.advisor_usernames).includes(user.username)
const openAdvisorPicker = row => {
  activeAdvisorRow.value = row
  advisorSearch.value = ''
  advisorPage.value = 1
  advisorCandidates.value = []
  advisorTotal.value = 0
  advisorDialogVisible.value = true
  fetchAdvisorCandidates()
}
const fetchAdvisorCandidates = async () => {
  const requestId = ++advisorRequestId
  advisorLoading.value = true
  try {
    const res = await api.getAwardAdvisorList({
      page: advisorPage.value,
      page_size: advisorPageSize.value,
      search: advisorSearch.value.trim(),
    })
    if (requestId !== advisorRequestId) return
    advisorCandidates.value = res.data?.list || []
    advisorTotal.value = res.data?.total || 0
    advisorNameMap.value = {
      ...advisorNameMap.value,
      ...Object.fromEntries(advisorCandidates.value.map(user => [user.username, user])),
    }
  } catch (error) {
    if (requestId === advisorRequestId) ElMessage.error(errorMessage(error))
  } finally {
    if (requestId === advisorRequestId) advisorLoading.value = false
  }
}
const onAdvisorSearch = () => {
  clearTimeout(advisorSearchTimer)
  advisorSearchTimer = setTimeout(() => {
    advisorPage.value = 1
    fetchAdvisorCandidates()
  }, 300)
}
const handleAdvisorPageChange = pageNumber => {
  advisorPage.value = pageNumber
  fetchAdvisorCandidates()
}
const handleAdvisorPageSizeChange = pageSizeValue => {
  advisorPageSize.value = pageSizeValue
  advisorPage.value = 1
  fetchAdvisorCandidates()
}
const addAdvisor = user => {
  const row = activeAdvisorRow.value
  if (!row) return
  const usernames = splitAdvisorUsernames(row.advisor_usernames)
  if (usernames.includes(user.username)) return
  usernames.push(user.username)
  row.advisor_usernames = usernames.join(' ')
  row.advisor_colleges = ''
  advisorNameMap.value = { ...advisorNameMap.value, [user.username]: user }
  markRowChanged(row)
}
const removeAdvisor = (row, username) => {
  row.advisor_usernames = splitAdvisorUsernames(row.advisor_usernames).filter(value => value !== username).join(' ')
  row.advisor_colleges = ''
  markRowChanged(row)
}
const exportValidationReport = async () => {
  const failedRows = isUnified.value ? filteredRows.value.filter(row => row.error) : reportErrors.value
  if (!failedRows.length) {
    ElMessage.info('暂无校验失败记录可导出')
    return
  }
  const exportColumns = [
    { key: 'sequence', label: '序号', width: 7 },
    ...columns.value.filter(column => column.key !== 'remark' && !studentProfileFields.includes(column.key)).map(column => ({ ...column, label: column.excelHeader || column.label, width: Math.round(column.width / 7) })),
    { key: 'advisor_usernames', label: '指导教师工号', width: 24 },
    { key: 'remark', label: '备注', width: 14 },
    { key: 'error', label: '校验失败原因', width: 48 },
  ]
  const { default: ExcelJS } = await import('exceljs')
  const workbook = new ExcelJS.Workbook()
  const sheet = workbook.addWorksheet('校验失败名单')
  sheet.columns = exportColumns.map(column => ({ header: column.label, width: column.width }))
  exportColumns.forEach((column, index) => {
    if (['member_student_ids', 'award_month', 'advisor_usernames'].includes(column.key)) sheet.getColumn(index + 1).numFmt = '@'
  })
  failedRows.forEach(row => sheet.addRow(exportColumns.map(column => row[column.key] || '')))
  const cellBorder = {
    top: { style: 'thin', color: { argb: 'FF000000' } },
    right: { style: 'thin', color: { argb: 'FF000000' } },
    bottom: { style: 'thin', color: { argb: 'FF000000' } },
    left: { style: 'thin', color: { argb: 'FF000000' } },
  }
  sheet.eachRow(row => {
    const isHeader = row.number === 1
    const reason = isHeader ? '' : String(row.getCell(exportColumns.length).value || '')
    row.height = isHeader ? 42 : Math.max(34, Math.min(82, Math.ceil(reason.length / 32) * 18))
    row.eachCell({ includeEmpty: true }, cell => {
      cell.font = { name: '宋体', size: isHeader ? 12 : 11, bold: isHeader, color: { argb: 'FF000000' } }
      cell.border = cellBorder
      cell.alignment = {
        horizontal: !isHeader && ['comp_name', 'project_name', 'error'].includes(exportColumns[cell.col - 1]?.key) ? 'left' : 'center',
        vertical: 'middle',
        wrapText: true,
      }
    })
  })
  sheet.autoFilter = { from: { row: 1, column: 1 }, to: { row: sheet.rowCount, column: exportColumns.length } }
  const sourceName = (validationSourceFile.value || (isUnified.value ? '统一导入' : `赛事${compID.value}`)).replace(/\.[^.]+$/, '').replace(/[\\/:*?"<>|]/g, '_')
  try {
    saveAs(new Blob([await workbook.xlsx.writeBuffer()]), `${sourceName}_校验失败名单.xlsx`)
  } catch (error) {
    ElMessage.error(error.message || '导出失败')
  }
}
const normalizeAwardLevel = value => {
  const text = String(value || '').replace(/[\s\u3000（）()]/g, '')
  if (['特等奖', '特等'].some(label => text.includes(label))) return '特等奖'
  if (['一等奖', '一等', '冠军', '金奖'].some(label => text.includes(label))) return '一等奖'
  if (['二等奖', '二等', '亚军', '银奖'].some(label => text.includes(label))) return '二等奖'
  if (['三等奖', '三等', '季军', '铜奖'].some(label => text.includes(label))) return '三等奖'
  return ''
}
const addRow = () => {
  draftVersion++
  previewValidated.value = false
  onlyErrors.value = false
  tableData.value.push({ ...Object.fromEntries(columns.value.map(c => [c.key, ''])), advisor_usernames: '', advisor_colleges: '', import_row_key: newImportRowKey(), _rowKey: ++nextRowKey })
  if (isUnified.value && detailKeys.value) {
    const row = tableData.value.at(-1)
    row.comp_name = detailName.value
    if (detailCompetitionID.value !== null) row.comp_id = detailCompetitionID.value
    detailKeys.value.add(row._rowKey)
  }
  currentPage.value = Math.ceil(filteredRows.value.length / pageSize.value)
}
const errorMessage = error => error.response?.data?.message || error.message || '操作失败'
const loadCompetitionName = async () => {
  try {
    const res = await api.getCompetitionDetail(compID.value)
    competitionName.value = res.data?.comp_name || ''
  } catch (error) { ElMessage.error(errorMessage(error)) }
}
const downloadTemplate = async () => {
  try {
    const blob = isUnified.value ? await api.getUnifiedAwardTemplate() : await api.getAwardTemplate(compID.value)
    if (blob.type?.includes('application/json')) throw new Error(JSON.parse(await blob.text()).message || '下载模板失败')
    saveAs(blob, isUnified.value ? '统一获奖名单导入模板.xlsx' : '获奖名单导入模板.xlsx')
  }
  catch (error) { ElMessage.error(errorMessage(error)) }
}
const excelIdentifier = (cell, displayed) => {
  if (cell?.t !== 'n') return displayed
  const raw = String(cell.v)
  return /^0+\d+$/.test(displayed) && /^\d+$/.test(raw) && Number(displayed) === cell.v ? displayed : raw
}
const excelAwardDate = (cell, displayed, date1904) => {
  if (cell?.t !== 'n' || !cell.z || !XLSX.SSF.is_date(cell.z)) return displayed
  const date = XLSX.SSF.parse_date_code(cell.v, { date1904 })
  if (!date || !date.m || !date.d) return displayed
  return [String(date.y).padStart(4, '0'), String(date.m).padStart(2, '0'), String(date.d).padStart(2, '0')].join('-')
}
const handleFileChange = async file => {
  if (!file || loading.value) return
  loadingText.value = '正在读取 Excel…'
  loading.value = true
  await nextTick()
  const started = performance.now()
  let parsed = false
  try {
    if (file.size > 20 * 1024 * 1024) throw new Error('Excel 文件不能超过20MB')
    const readStarted = performance.now()
    const buffer = await file.arrayBuffer()
    const readDuration = performance.now() - readStarted
    const parseStarted = performance.now()
    const workbook = XLSX.read(buffer, { type: 'array', sheets: [0], cellNF: true })
    const firstSheet = workbook.Sheets[workbook.SheetNames[0]]
    const usedRange = firstSheet?.['!ref'] ? XLSX.utils.decode_range(firstSheet['!ref']) : null
    if (usedRange && usedRange.e.r > 10000) throw new Error('Excel 数据区域超过10000行，请拆分后导入')
    const rows = XLSX.utils.sheet_to_json(firstSheet, { header: 1, defval: '', raw: false })
    const headers = (rows[0] || []).map(v => String(v).trim())
    const columnIndexes = Object.fromEntries(columns.value.map(column => [column.key, headers.indexOf(column.excelHeader || column.label)]))
    if (columnIndexes.college < 0) columnIndexes.college = headers.indexOf('所属学院')
    // 2026-12-09：表头改为「获奖时间（20XX-XX）」，同时兼容历史模板的旧表头。
    for (const alias of ['获奖时间（20XX-XX）', '获奖时间（年/月）', '获奖时间', '获奖时间（年/月/日）']) {
      if (columnIndexes.award_month >= 0) break
      columnIndexes.award_month = headers.indexOf(alias)
    }
    const advisorIndex = headers.indexOf('指导教师工号')
    const advisorCollegeIndex = headers.indexOf('指导教师所在学院')
    const date1904 = Boolean(workbook.Workbook?.WBProps?.date1904)
    const missing = columns.value.filter(c => c.key !== 'remark' && !c.optional && columnIndexes[c.key] < 0)
    if (missing.length) throw new Error(`缺少字段：${missing.map(c => c.label).join('、')}，请下载新版模板`)
    const data = []
    for (let i = 1; i < rows.length; i++) {
      const row = rows[i]
      if (String(row[0] || '').trim().startsWith('说明：')) break
      if (String(row[0] || '').trim() === '示例') continue
      const item = Object.fromEntries(columns.value.map(c => [c.key, String(row[columnIndexes[c.key]] || '').trim()]))
      const cellAt = index => index < 0 ? undefined : firstSheet[XLSX.utils.encode_cell({ r: usedRange.s.r + i, c: usedRange.s.c + index })]
      item.member_student_ids = excelIdentifier(cellAt(columnIndexes.member_student_ids), item.member_student_ids)
      const participation = awardParticipationOptions.find(option => option.label === item.participation_type)
      if (participation) item.participation_type = participation.value
      item.award_month = excelAwardDate(cellAt(columnIndexes.award_month), item.award_month, date1904)
      item.advisor_usernames = excelIdentifier(cellAt(advisorIndex), String(row[advisorIndex] || '').trim())
      item.advisor_colleges = String(row[advisorCollegeIndex] || '').trim()
      const dottedMonth = /^(\d{4})\.(\d{1,2})$/.exec(item.award_month)
      if (dottedMonth) item.award_month = `${dottedMonth[1]}-${dottedMonth[2].padStart(2, '0')}`
      if (item.award_name) {
        const awardLevel = normalizeAwardLevel(item.award_name)
        if (awardLevel) item.award_name = awardLevel
        else item.error = `获奖等级“${item.award_name}”无法识别，请选择特等奖、一等奖、二等奖、三等奖、金银铜奖或冠亚季军`
      }
      if (!Object.values(item).some(Boolean)) continue
      item.import_row_key = newImportRowKey()
      item.row_number = i + 1
      data.push(item)
    }
    if (data.length > 5000) throw new Error('每批最多导入5000行')
    draftVersion++
    validationIssue.value = null
    importIssue.value = null
    parsed = true
    tableData.value = identifyRows(data)
    closeDetails()
    detailKeys.value = null
    summaryPage.value = 1
    previewValidated.value = false
    onlyErrors.value = false
    currentPage.value = 1
    fileName.value = file.name
    validationDialogVisible.value = false
    if (validationErrorCount.value) saveValidationReport('local')
    else validationReport.value = []
    console.info('[award-import] file parsed', { duration_ms: Math.round(performance.now() - started), read_ms: Math.round(readDuration), parse_ms: Math.round(performance.now() - parseStarted), rows: data.length })
    void loadAdvisorNameCache(tableData.value)
    ElMessage.success(`已读取 ${data.length} 条获奖记录`)
  } catch (error) { ElMessage.error(errorMessage(error)) }
  finally { loading.value = false }
  if (parsed) await previewImport()
}
const importPayload = rows => rows.map(({ _rowKey, sequence, comp_year, comp_code, competition, candidates, team_members, possible_duplicates, split_group, overlap_group, ...row }) => row)
const confirmTeamOverlap = async row => {
  const token = row.overlap_group
  const group = pendingRows.value.filter(item => item.overlap_group === token)
  const rosters = group.map(item => {
    const members = item.team_members.map(m => `${m.name}（${m.student_id}）`).join('、')
    return `${item.project_name} · ${item.track || '未填赛道'}\n${members}`
  })
  try {
    await ElMessageBox.confirm(
      `${row.award_month} · ${row.award_category}${row.award_name}\n${rosters.join('\n\n')}\n请核对每支团队的证明。如有重复，取消后删除重复行。`,
      '多人团队成员重合',
      { confirmButtonText: '已核实为不同获奖', cancelButtonText: '取消', type: 'warning', customClass: 'award-split-confirm', autofocus: false },
    )
  } catch (reason) {
    if (reason === 'cancel' || reason === 'close') return
    throw reason
  }
  for (const item of group) {
    markRowChanged(item)
    item.separate_group = token
  }
  await previewImport()
}
const resolveSplit = async (row, combine) => {
  const group = pendingRows.value.filter(item => item.split_group === row.split_group)
  const roster = new Map(group.map(item => {
    const member = item.team_members[0]
    return [member.student_id, member.name]
  }))
  if (roster.size < 2) return previewImport()
  if (combine && new Set(group.map(item => item.remark || '')).size > 1) {
    ElMessage.warning('各行备注不同，请先核对并统一备注，再合成团队。')
    return
  }
  const names = [...roster].map(([id, name]) => `${name}（${id}）`).join('、')
  const choice = combine ? '合成一支团队' : '按个人分别导入'
  const note = combine ? '合并后按首行的指导老师顺序重新校验，尚未写入数据库。' : '确认这些学生为独立获奖后，将重新校验每行。'
  try {
    await ElMessageBox.confirm(`${row.project_name}，${row.award_category}${row.award_name}，共 ${roster.size} 人。\n${names}\n${note}`,
      '核对分行填写的获奖', { confirmButtonText: choice, cancelButtonText: '取消', type: 'warning', customClass: 'award-split-confirm' })
  } catch (reason) {
    if (reason === 'cancel' || reason === 'close') return
    throw reason
  }
  if (combine) {
    const [first, ...rest] = group
    markRowChanged(first)
    first.member_student_ids = [...roster.keys()].join('、')
    first.participation_type = 'team'
    first.import_row_key = newImportRowKey()
    const removed = new Set(rest.map(item => item._rowKey))
    tableData.value = tableData.value.filter(item => !removed.has(item._rowKey))
  } else {
    for (const item of group) {
      const token = item.split_group
      markRowChanged(item)
      item.participation_type = 'individual'
      item.separate_group = token
    }
  }
  await previewImport()
}
const confirmDuplicate = (row, choice) => {
  const target = row.possible_duplicates.find(award => award.id === choice)
  row.duplicate_decision = target ? 'merge' : choice
  row.merge_award_id = target?.id
  row.merge_version = target?.update_time
  row.duplicate_award_ids = row.possible_duplicates.map(award => award.id)
  void previewImport()
}
const importTimedOut = (error, status) => error.code === 'ECONNABORTED' || status === 408 || status === 504
const previewImport = async () => {
  if (loading.value || !pendingRows.value.length) return
  loading.value = true
  const version = draftVersion
  const unified = isUnified.value
  validationIssue.value = null
  loadingText.value = unified ? '正在自动匹配赛事并校验获奖数据…' : '正在校验获奖数据…'
  previewValidated.value = false
  try {
    const submitted = pendingRows.value
    const res = unified ? await api.previewUnifiedAwards(importPayload(submitted)) : await api.previewAwardImport(compID.value, importPayload(submitted))
    if (version !== draftVersion) return
    if (!Array.isArray(res.data?.rows) || res.data.rows.length !== submitted.length) {
      validationIssue.value = { text: '服务器未返回完整校验结果，请重试校验。' }
      return
    }
    const rows = mergeImportResults(res.data.rows, submitted)
    if (!unified) {
      saveValidationReport('preview', rows, res.data)
      return
    }
    requireRegistration.value = res.data.require_registration
    importYear.value = res.data.import_year || importYear.value
    saveValidationReport('preview', rows, res.data)
    previewValidated.value = true
    ElMessage.success(`校验完成，${res.data.ready_count || 0} 行可导入，${res.data.existing_count || 0} 行重复，${res.data.fail_count || 0} 行失败`)
  } catch (error) {
    if (version !== draftVersion || error.code === 'ERR_CANCELED') return
    const { status, detail, requestID } = readRequestFailure(error)
    if (status === 401) {
      validationIssue.value = { requestID, text: '登录已失效，名单已保留。请重新登录后重试校验。', login: true }
    } else if (importTimedOut(error, status)) {
      validationIssue.value = { requestID, text: '校验超时，名单已保留。请重试校验。' }
    } else {
      validationIssue.value = { requestID, text: detail || '自动校验失败，请重试。' }
    }
  } finally { loading.value = false }
}
const submitImport = async () => {
  if (loading.value) return
  if (isUnified.value && !previewValidated.value) {
    ElMessage.warning('请等待自动校验完成；校验失败时可点击重试')
    return
  }
  if (!tableData.value.length) {
    ElMessage.warning('请先导入或新增数据')
    return
  }
  const submitted = pendingRows.value
  if (!submitted.length) {
    ElMessage.info('当前数据已处理完成，无需重复提交')
    return
  }
  loadingText.value = '正在校验并导入，请稍候…'
  loading.value = true
  importIssue.value = null
  const started = performance.now()
  try {
    const rows = importPayload(submitted)
    const res = isUnified.value ? await api.importUnifiedAwards(rows) : await post(`/api/award/import?comp_id=${compID.value}`, { rows }, { timeout: 120000, handleErrorLocally: true })
    console.info('[award-import] submit completed', { duration_ms: Math.round(performance.now() - started), rows: submitted.length })
    if (!Array.isArray(res.data?.rows) || res.data.rows.length !== submitted.length) {
      importIssue.value = { text: '服务器未返回完整的导入状态，请先查看获奖列表核实本次结果。', checkStatus: true }
      return
    }
    const resultRows = mergeImportResults(res.data.rows, submitted)
    saveValidationReport('server', resultRows, res.data)
    if (resultRows.some(row => row.error)) {
      openValidationReport()
      return
    }
    ElMessage.success(res.message || '导入成功')
  } catch (error) {
    if (error.code === 'ERR_CANCELED') return
    const { status, requestID } = readRequestFailure(error)
    if (importTimedOut(error, status)) {
      importIssue.value = { requestID, text: '导入请求超时，结果尚未确认。请先查看获奖列表，核实后再决定是否重新导入。', checkStatus: true }
      return
    }
    const failedRows = error.response?.data?.data?.rows
    console.info('[award-import] submit failed', { duration_ms: Math.round(performance.now() - started), rows: submitted.length, status: error.response?.status || 'network' })
    if (Array.isArray(failedRows) && failedRows.length === submitted.length) {
      const resultRows = mergeImportResults(failedRows, submitted)
      saveValidationReport('server', resultRows)
      const firstError = resultRows.find(row => row.error)
      if (firstError) showErrorRow(firstError)
      openValidationReport()
    } else {
      importIssue.value = submissionFeedback(error, '获奖列表')
    }
  } finally {
    loading.value = false
    if (isUnified.value) previewValidated.value = false
  }
}
onMounted(() => {
  if (!isUnified.value) loadCompetitionName()
})
watch(() => route.fullPath, () => {
  clearRows()
  competitionName.value = ''
  if (!isUnified.value) loadCompetitionName()
})
</script>
<template>
  <div class="import-page">
    <el-card class="toolbar-card" shadow="never">
      <template #header>
        <div class="page-title">
          <strong>{{ isUnified ? '统一导入获奖名单' : (competitionName || `赛事 ${compID}`) }}</strong>
          <span>{{ isUnified ? '一个 Excel 文件可填写多个赛事' : '获奖名单导入' }}</span>
        </div>
      </template>
      <div class="actions">
        <el-button type="primary" :icon="Download" @click="downloadTemplate">下载模板</el-button>
        <FileUploadField
          class="import-file-picker"
          variant="button"
          selection-only
          :multiple="false"
          :show-file-list="false"
          :accept="importPolicy.accept"
          :max-size-mb="importPolicy.maxSizeMb"
          :max-files="1"
          :disabled="loading"
          button-text="导入excel文件"
          helper-text=""
          @select="handleFileChange"
        />
        <span>{{ fileName }}</span>
        <span v-if="isUnified">导入年份：{{ importYear }}年</span>
      </div>
    </el-card>
    <RequestIssue :issue="importIssue" :status-to="{ name: 'AwardList' }" status-label="查看获奖列表" />
    <RequestIssue v-if="!isUnified" :issue="validationIssue" retry retry-label="重试校验" @retry="previewImport" />
    <el-card v-if="isUnified" class="competition-summary-card" shadow="never">
      <div class="preview-header summary-preview-header">
        <div class="summary-header-left">
          <strong>赛事匹配与导入汇总（{{ competitionSummaries.length }} 组）</strong>
          <el-button type="primary" size="default" :disabled="loading || !tableData.length" @click="openDetails()">查看全部明细</el-button>
          <el-button type="danger" size="default" :disabled="loading || !validationErrorCount" @click="openDetails(null, true)">查看问题</el-button>
        </div>
        <span class="summary-counts">共 {{ tableData.length }} 条｜{{ mergeCount ? "可导入" : "可新增" }} {{ previewValidated ? readyCount : pendingRows.length ? '待校验' : 0 }} 条｜重复 {{ duplicateCount }} 条｜待修正 {{ validationErrorCount }} 条</span>
      </div>
      <div v-if="loading" class="unified-actions">
        <span role="status">{{ loadingText }}</span>
      </div>
      <RequestIssue :issue="validationIssue" retry retry-label="重试校验" @retry="previewImport" />
      <el-table :data="summaryRows" border height="100%" class="competition-summary-table" v-loading="loading" :element-loading-text="loadingText" :header-cell-style="{ textAlign: 'center' }" :cell-style="{ textAlign: 'center' }">
        <template #empty>
          <el-empty
            :description="tableData.length ? '暂无可展示的赛事汇总' : '请先上传 Excel 文件导入数据'"
            :image-size="80"
          />
        </template>
        <el-table-column prop="comp_name" label="赛事名称" min-width="220" />
        <el-table-column label="匹配状态" width="140">
          <template #default="{ row }">
            <el-select v-if="row.match_status === 'ambiguous'" placeholder="请选择目标赛事" :disabled="loading" @change="id => chooseCompetition(row, id)">
              <el-option v-for="comp in row.candidates" :key="comp.id" :label="`${comp.comp_name}（系统编号${comp.comp_code}）`" :value="comp.id" />
            </el-select>
            <el-tag v-else :type="row.match_status === 'matched' ? 'success' : 'warning'">{{ row.match_status === 'matched' ? '已匹配' : row.match_status ? '未匹配' : '待校验' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="total" label="总行数" width="80" />
        <el-table-column prop="ready" label="可导入" width="80" />
        <el-table-column prop="success" label="已导入" width="80" />
        <el-table-column prop="existing" label="重复" width="70" />
        <el-table-column label="失败" width="70"><template #default="{ row }"><el-button v-if="row.failed" link type="danger" :disabled="loading" @click="openDetails(row, true)">{{ row.failed }}</el-button><span v-else>0</span></template></el-table-column>
        <el-table-column label="操作" width="90">
          <template #default="{ row }"><el-button link type="primary" :disabled="loading" @click="openDetails(row)">查看明细</el-button></template>
        </el-table-column>
      </el-table>
      <div class="summary-table-footer">
        <el-pagination v-model:current-page="summaryPage" v-model:page-size="summarySize" :page-sizes="[20, 50, 100]" :total="competitionSummaries.length" :disabled="loading" layout="total, sizes, prev, pager, next" class="summary-pagination" />
        <el-button type="primary" :loading="loading" :disabled="!canSubmitUnifiedImport" @click="submitImport">
          {{ unifiedImportButtonText }}
        </el-button>
      </div>
    </el-card>
    <component :is="isUnified ? ElDialog : 'div'" :class="isUnified ? 'unified-detail-dialog' : 'preview-host'" v-bind="isUnified ? { modelValue: detailVisible, title: `导入数据预览｜${detailName}（${filteredRows.length} 条）`, width: 'min(1200px, 94vw)', alignCenter: true, appendToBody: true, destroyOnClose: true, closeOnClickModal: false, transition: { css: false } } : {}" @update:model-value="value => { if (isUnified) detailVisible = value }">
    <el-card class="preview-card" shadow="never">
      <template #header>
        <div class="preview-header">
          <span>导入数据预览（{{ filteredRows.length }} 条获奖，{{ teamMemberCount(filteredRows) }} 人次）</span>
          <div class="preview-header-actions">
            <el-button v-if="!isUnified && reportErrors.length" type="danger" plain :disabled="loading" @click="openValidationReport">查看校验结果</el-button>
            <el-button :icon="Plus" :disabled="loading" @click="addRow">新增一条</el-button>
          </div>
        </div>
      </template>
      <el-alert title="一行填写一项获奖，成员学号用逗号或顿号分隔。多人建议团体，只有一名成员时请选择赛制。" type="info" :closable="false" />
      <div v-if="isUnified" class="preview-controls">
        <el-checkbox v-model="onlyErrors" :disabled="loading" @change="currentPage = 1">只看失败行</el-checkbox>
        <el-button :disabled="loading || !filteredRows.some(row => row.error)" @click="exportValidationReport">导出失败名单（{{ filteredRows.filter(row => row.error).length }} 条）</el-button>
        <span>修改保留在本次草稿中，关闭弹窗后自动校验，再回主页面统一提交。</span>
        <span v-if="previewValidated">{{ requireRegistration ? '要求目标赛事审核通过的报名' : '当前允许免报名导入' }}</span>
      </div>
      <div v-if="advisorLookupPending || advisorLookupFailed" class="preview-controls" role="status">
        <span>{{ advisorLookupPending ? '正在补充指导教师姓名…' : '部分教师姓名暂未加载' }}</span>
        <el-button v-if="advisorLookupFailed && !advisorLookupPending" link type="primary" @click="loadAdvisorNameCache(tableData)">重试</el-button>
      </div>
      <div v-if="loading" class="preview-controls" role="status">{{ loadingText }}</div>
      <el-table class="preview-table" :data="pageRows" row-key="_rowKey" v-loading="loading" :element-loading-text="loadingText" border height="100%">
        <template #empty>
          <el-empty
            :description="tableData.length ? '当前筛选下暂无数据' : '请先上传 Excel 文件导入数据'"
            :image-size="80"
          />
        </template>
        <el-table-column align="center" header-align="center" type="index" :index="index => isUnified ? (pageRows[index]?.row_number || tableData.indexOf(pageRows[index]) + 1) : (currentPage - 1) * pageSize + index + 1" :label="isUnified ? 'Excel行号' : '序号'" :width="isUnified ? 95 : 65" fixed />
        <el-table-column align="center" header-align="center" v-for="column in columns.filter(column => column.key !== 'remark')" :key="column.key" :label="column.label" :min-width="column.width">
          <template #default="{ row }">
            <template v-if="column.key === 'member_student_ids'">
              <el-input v-model="row.member_student_ids" :disabled="loading" @input="changeStudentNumber(row)" @change="previewStudent(row)" @keydown.enter="$event.target.blur()" />
              <span v-if="row.student_error" role="status">{{ row.student_error }}</span>
            </template>
            <template v-else-if="studentProfileFields.includes(column.key)">
              <div v-for="member in row.team_members" :key="member.student_id">{{ member[column.key] }}</div>
            </template>
            <el-select
              v-else-if="column.key === 'participation_type'"
              v-model="row.participation_type"
              :placeholder="teamMemberCount([row]) > 1 ? '建议团体' : '请选择赛制'"
              :disabled="loading"
              clearable
              @change="markRowChanged(row)"
            >
              <el-option v-for="option in awardParticipationOptions" :key="option.value" v-bind="option" />
            </el-select>
            <el-select v-else-if="column.key === 'award_category'" v-model="row[column.key]" :disabled="loading" @change="markRowChanged(row)">
              <el-option v-for="category in categories" :key="category" :label="category" :value="category" />
            </el-select>
            <el-select
              v-else-if="column.key === 'award_name'"
              v-model="row[column.key]"
              clearable
              placeholder="请选择等级"
              :disabled="loading"
              @change="markRowChanged(row)"
            >
              <el-option v-for="level in awardLevels" :key="level" :label="level" :value="level" />
            </el-select>
            <el-input
              v-else-if="column.key === 'award_month' && row.award_month && !/^\d{4}-(0[1-9]|1[0-2])$/.test(row.award_month)"
              :model-value="row.award_month"
              :disabled="loading"
              @change="value => { row.award_month = value; markRowChanged(row) }"
            />
            <el-date-picker
              v-else-if="column.key === 'award_month'"
              v-model="row[column.key]"
              type="month"
              format="YYYY-MM"
              value-format="YYYY-MM"
              placeholder="选择月份"
              clearable
              :disabled="loading"
              style="width: 140px; max-width: 100%"
              @change="markRowChanged(row)"
            />
            <el-input v-else v-model="row[column.key]" :aria-label="column.label" :disabled="loading" @input="markRowChanged(row, column.key)" />
          </template>
        </el-table-column>
        <el-table-column align="center" header-align="center" prop="advisor_usernames" label="指导老师" min-width="180">
          <template #default="{ row }">
            <div class="advisor-selection">
              <el-tag v-for="(advisor, index) in selectedAdvisorsForRow(row)" :key="`${advisor.username}-${index}`" :closable="!loading" :disable-transitions="true" @close="removeAdvisor(row, advisor.username)">
                <span class="advisor-tag-name" :title="advisorDisplayName(advisor)" @click="openAdvisorPicker(row)">{{ advisorDisplayName(advisor) }}</span>
              </el-tag>
              <el-button v-if="!row.advisor_usernames" link type="primary" :disabled="loading" @click="openAdvisorPicker(row)">选择指导老师</el-button>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="center" header-align="center" label="导入状态" width="140">
          <template #default="{ row }"><el-tag :type="importState(row).type">{{ importState(row).label }}</el-tag></template>
        </el-table-column>
        <el-table-column label="校验结果" min-width="260">
          <template #default="{ row }">
            <div>{{ row.error }}</div>
            <el-button v-if="row.overlap_group" link type="primary" :disabled="loading" @click="confirmTeamOverlap(row)">核对重合团队</el-button>
            <template v-else-if="row.split_group">
              <el-button link type="primary" :disabled="loading" @click="resolveSplit(row, true)">合成一支团队</el-button>
              <el-button link :disabled="loading" @click="resolveSplit(row, false)">按个人分别导入</el-button>
            </template>
            <template v-else-if="row.possible_duplicates?.length && !['imported', 'existing'].includes(row.import_status)">
              <div v-for="award in row.possible_duplicates" :key="award.id">
                <template v-if="award.source === 'supplement' && !award.can_merge && !award.partial_members">
                  #{{ award.id }} 学生申报不在审核范围内，请联系校级管理员核对。
                </template>
                <template v-else>
                  <strong v-if="award.partial_members">部分成员重合，不能覆盖原记录。</strong>
                  #{{ award.id }} {{ award.source === 'supplement' ? '学生申报' : '已有获奖' }} · {{ award.project_name || '未填项目名' }} · {{ award.track || '未填赛道' }} · {{ award.award_time?.slice(0, 7) }} · {{ award.award_level }} · {{ award.status === 'draft' ? '待审核' : '已通过' }}
                  <AwardComparison v-if="award.members" :award="award" :current="row.team_members" />
                </template>
              </div>
              <el-select :model-value="row.duplicate_decision === 'merge' ? row.merge_award_id : row.duplicate_decision" placeholder="请选择处理方式" :disabled="loading" @change="choice => confirmDuplicate(row, choice)">
                <el-option v-for="award in row.possible_duplicates.filter(item => item.can_merge)" :key="award.id"
                  :label="`合并并更新申报 #${award.id}`" :value="award.id" />
                <el-option label="保留已有记录" value="keep" />
                <el-option label="新增独立获奖（不同事项）" value="new" />
              </el-select>
              <div v-if="row.duplicate_decision === 'merge'">以本行项目、赛道及奖项为准，保留原证明和审核进度。</div>
            </template>
            <el-button v-else-if="row.error === '相似获奖记录已变化，请重新核对后提交'" link type="primary" :disabled="loading" @click="previewImport">重新校验</el-button>
          </template>
        </el-table-column>
        <el-table-column align="center" header-align="center" prop="remark" label="备注" :min-width="140">
          <template #default="{ row }">
            <el-input v-model="row.remark" :disabled="loading" @input="markRowChanged(row)" />
          </template>
        </el-table-column>
        <el-table-column align="center" header-align="center" label="操作" width="70" fixed="right"><template #default="{ row }"><el-button link type="danger" :icon="Delete" :disabled="loading" @click="removeRow(row)" /></template></el-table-column>
      </el-table>
      <div class="footer">
        <el-pagination v-model:current-page="currentPage" v-model:page-size="pageSize" :page-sizes="[20, 50, 100]" :total="filteredRows.length" :disabled="loading" layout="total, sizes, prev, pager, next" />
        <el-button v-if="isUnified" type="primary" :disabled="loading" @click="closeDetails">完成编辑</el-button>
        <template v-else><el-button :disabled="loading" @click="clearRows">清空</el-button><el-button type="primary" :icon="CircleCheck" :loading="loading" :disabled="!pendingRows.length" @click="submitImport">提交导入</el-button></template>
      </div>
    </el-card>
    </component>
    <el-dialog v-if="!isUnified" v-model="validationDialogVisible" title="校验失败结果" width="min(1100px, 94vw)" append-to-body destroy-on-close align-center>
      <template #header="{ titleId, titleClass }">
        <div class="validation-dialog-header">
          <span :id="titleId" :class="titleClass">校验失败结果</span>
          <el-button :icon="Download" type="primary" plain @click="exportValidationReport">导出校验失败名单（{{ reportErrors.length }} 行）</el-button>
        </div>
      </template>
      <div class="validation-dialog-summary">
        <el-alert type="warning" :closable="false" show-icon>
          <template #title>
            <div class="validation-alert-content">
              <span class="validation-alert-text">{{ validationSummary }}请修正未导入的数据后重新提交，已成功导入和已存在的记录无需重复处理。</span>
            </div>
          </template>
        </el-alert>
      </div>
      <el-table :data="reportPageRows" row-key="_rowKey" border max-height="48vh" class="validation-result-table">
        <el-table-column align="center" header-align="center" prop="sequence" label="序号" width="75" />
        <el-table-column v-if="isUnified" prop="row_number" label="Excel行号" width="100" />
        <el-table-column v-if="isUnified" prop="comp_name" label="赛事名称" min-width="200" />
        <el-table-column align="center" header-align="center" prop="member_student_ids" label="成员学号" width="200" />
        <el-table-column align="center" header-align="center" prop="project_name" label="参赛项目名称" min-width="180" />
        <el-table-column align="center" header-align="center" prop="error" label="未导入原因" min-width="300" />
        <el-table-column align="center" header-align="center" label="操作" width="110" fixed="right"><template #default="{ row }"><el-button link type="primary" @click="locateReportRow(row)">定位修改</el-button></template></el-table-column>
      </el-table>
      <template #footer>
        <div class="validation-dialog-footer">
          <el-pagination v-model:current-page="reportPage" v-model:page-size="reportPageSize" :page-sizes="[20, 50, 100]" :total="reportErrors.length" layout="total, sizes, prev, pager, next" />
        </div>
      </template>
    </el-dialog>
    <el-dialog v-model="advisorDialogVisible" title="选择指导老师" width="800px" append-to-body align-center>
      <div class="advisor-search">
        <el-input v-model="advisorSearch" placeholder="搜索教师姓名或工号" clearable @input="onAdvisorSearch" @clear="onAdvisorSearch" />
      </div>
      <el-table :data="advisorCandidates" border stripe v-loading="advisorLoading" height="350" style="width: 100%">
        <el-table-column prop="username" label="工号" width="140" align="center" />
        <el-table-column prop="name" label="姓名" width="120" align="center" />
        <el-table-column prop="college" label="所属单位" min-width="200" align="center" />
        <el-table-column label="当前角色" width="130" align="center">
          <template #default="{ row }">
            <el-tag size="small">{{ advisorRoleLabel(row.role_code) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" align="center" fixed="right">
          <template #default="{ row }">
            <el-button type="primary" link :disabled="isAdvisorSelected(row)" @click="addAdvisor(row)">
              {{ isAdvisorSelected(row) ? '已添加' : '添加' }}
            </el-button>
          </template>
        </el-table-column>
        <template #empty><el-empty description="暂无符合条件的教职工" /></template>
      </el-table>
      <div class="advisor-pagination">
        <el-pagination
          v-model:current-page="advisorPage"
          v-model:page-size="advisorPageSize"
          :page-sizes="[10, 20, 30]"
          :total="advisorTotal"
          layout="total, sizes, prev, pager, next"
          @current-change="handleAdvisorPageChange"
          @size-change="handleAdvisorPageSizeChange"
        />
      </div>
      <template #footer><el-button type="primary" @click="advisorDialogVisible = false">完成</el-button></template>
    </el-dialog>
  </div>
</template>
<style>
.award-split-confirm .el-message-box__message {
  white-space: pre-line;
  max-height: 50vh;
  overflow-y: auto;
  overflow-wrap: anywhere;
}
</style>

<style scoped>
.import-page {
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  min-height: 0;
  overflow: hidden;
  padding: var(--container-padding);
}
.toolbar-card { flex: 0 0 auto; }
.competition-summary-card { flex: 1 1 auto; min-height: 0; }
.competition-summary-card :deep(.el-card__body) { height: 100%; box-sizing: border-box; display: flex; flex-direction: column; min-height: 0; }
.competition-summary-table { flex: 1 1 auto; min-height: 0; }
.summary-table-footer { display: flex; align-items: center; justify-content: flex-end; gap: 12px; flex-wrap: wrap; margin-top: 12px; }
.summary-pagination { margin-top: 0; justify-content: flex-end; }
.unified-actions { flex: 0 0 auto; display: flex; gap: 12px; flex-wrap: wrap; align-items: center; justify-content: flex-end; margin-top: 12px; }
.unified-actions > [role="status"] { margin-right: auto; color: #606266; font-size: 14px; }
.summary-counts { font-size: 14px; color: #606266; }
.summary-header-left { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.preview-host { display: flex; flex: 1; min-height: 0; }
.unified-detail-dialog .preview-card { height: 72vh; }
.unified-detail-dialog :deep(.el-dialog__body) { padding-top: 0; }
.preview-card { display: flex; flex: 1 1 auto; flex-direction: column; min-height: 0; }
.preview-card :deep(.el-card__header) { flex: 0 0 auto; }
.preview-card :deep(.el-card__body) { display: flex; flex: 1 1 auto; flex-direction: column; min-height: 0; overflow: hidden; }
.competition-summary-table { margin-top: 10px; }
:deep(.preview-card.el-card) { display: flex; flex: 1 1 auto; flex-direction: column; min-height: 0; }
:deep(.preview-card .el-card__header) { flex: 0 0 auto; }
:deep(.preview-card .el-card__body) { display: flex; flex: 1 1 auto; flex-direction: column; min-height: 0; }
:deep(.preview-card .el-alert) { flex: 0 0 auto; }
.page-title { display: flex; align-items: baseline; flex-wrap: wrap; gap: 12px; }
.page-title strong { font-size: 18px; }
.preview-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.preview-header-actions { display: flex; align-items: center; }
.preview-table { flex: 1 1 auto; min-height: 0; margin-top: 12px; }
:deep(.preview-table .el-input__inner),
:deep(.preview-table .el-select__selected-item),
:deep(.preview-table .el-select__input) { text-align: center; }
:deep(.preview-table .el-select__selection) { justify-content: center; }
.preview-controls { display: flex; flex: 0 0 auto; align-items: center; gap: 16px; margin-top: 8px; }
.preview-controls { color: #606266; font-size: 14px; }
.actions, .footer { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.actions { align-items: flex-start; }
.actions :deep(.file-upload-field.import-file-picker) { width: auto; flex: 0 0 auto; }
.actions :deep(.import-file-picker .file-upload-field__button) {
  box-sizing: border-box;
  height: 32px;
  min-height: 32px;
  padding: 8px 15px;
  border: 1px solid var(--el-color-primary);
  border-radius: var(--el-border-radius-base);
  background: var(--el-color-primary);
  color: var(--el-color-white);
  font-family: var(--el-font-family);
  font-size: 14px;
  font-weight: var(--el-font-weight-primary);
  line-height: 1;
  gap: 5px;
  white-space: nowrap;
}
.actions :deep(.import-file-picker .file-upload-field__button:hover) {
  border-color: var(--el-color-primary-light-3);
  background: var(--el-color-primary-light-3);
}
.footer { flex: 0 0 auto; justify-content: flex-end; margin-top: 12px; }
.validation-result-table { margin-top: 16px; }
.advisor-selection { display: flex; align-items: center; justify-content: center; flex-wrap: wrap; gap: 6px; }
.advisor-tag-name { cursor: pointer; }
:deep(.advisor-selection .el-tag) { max-width: 100%; }
:deep(.advisor-selection .el-tag__content) { min-width: 0; overflow: hidden; text-overflow: ellipsis; }
.advisor-search { margin-bottom: 12px; }
.advisor-pagination { display: flex; justify-content: flex-end; margin-top: 16px; }
.validation-dialog-summary { min-width: 0; }
.validation-dialog-header { display: flex; align-items: center; gap: 16px; flex-wrap: wrap; padding-right: 32px; }
:deep(.validation-dialog-summary .el-alert__content) { flex: 1 1 auto; min-width: 0; }
.validation-alert-content { display: flex; align-items: center; gap: 16px; width: 100%; padding-right: 12px; }
.validation-alert-text { white-space: normal; }
.validation-dialog-footer { display: flex; align-items: center; justify-content: flex-end; gap: 12px; flex-wrap: wrap; }
</style>
