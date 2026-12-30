<script setup>
import { ref, computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import api from '@/api'
import RequestIssue from '@/components/RequestIssue.vue'
import { awardCategories } from '@/config/awardOptions'
import { listFeedback, submissionFeedback } from '@/utils/requestFeedback'

const route = useRoute()
const router = useRouter()
const compId = Number(route.params.compId)

const compName = ref('')
const reviewEndTime = ref('')
const allReviewed = ref(false)
const hasAward = ref(false)
const resultList = ref([])
const loading = ref(true)
const loadIssue = ref(null)

const loadData = async () => {
  loading.value = true
  loadIssue.value = null
  try {
    const res = await api.getReviewResultList({ comp_id: compId }, { handleErrorLocally: true })
    const data = res.data || res
    compName.value = data.comp_name || ''
    reviewEndTime.value = data.review_end_time || ''
    allReviewed.value = data.all_reviewed || false
    hasAward.value = data.has_award || false
    resultList.value = data.list || []
    quotas.value = (data.award_hierarchy || []).map(level => ({ level, count: 0 }))
  } catch (error) {
    if (error.code !== 'ERR_CANCELED') loadIssue.value = listFeedback(error, '评审结果', resultList.value.length > 0)
  } finally {
    loading.value = false
  }
}

const goBack = () => {
  router.push('/review')
}

const dialogOpen = ref(false)
const quotas = ref([])
const awardCategory = ref('')
const awardDate = ref('')
const generating = ref(false)
const submitIssue = ref(null)

const totalSlots = computed(() => quotas.value.reduce((sum, item) => sum + item.count, 0))
const quotaError = computed(() => {
  if (quotas.value.some(item => !Number.isInteger(item.count) || item.count < 0)) return '请填写非负整数名额'
  if (totalSlots.value > resultList.value.length) return '获奖名额超过已评审作品总数'
  if (!totalSlots.value) return '至少分配一个获奖名额'
  return ''
})
const preview = computed(() => {
  if (quotaError.value) return []
  const rows = []
  for (const { level, count } of quotas.value) {
    for (let i = 0; i < count; i++) rows.push({ ...resultList.value[rows.length], level })
  }
  return rows
})

const handleConfirm = () => {
  if (!reviewEndTime.value || new Date(reviewEndTime.value) > new Date()) {
    ElMessage.warning('评审窗口尚未结束，无法确认结果')
    return
  }
  const levels = quotas.value.map(item => item.level)
  if (!levels.length || levels.some(level => !level) || new Set(levels).size !== levels.length) {
    ElMessage.warning('请先在报名设置中配置有效且不重复的奖项等级')
    return
  }
  submitIssue.value = null
  dialogOpen.value = true
}

const generateAwards = async () => {
  generating.value = true
  submitIssue.value = null
  try {
    await api.confirmReviewResult({
      comp_id: compId, award_category: awardCategory.value, award_date: awardDate.value, award_counts: quotas.value,
    }, { handleErrorLocally: true })
    dialogOpen.value = false
    hasAward.value = true
    ElMessage.success('获奖名单已生成')
    await loadData()
  } catch (error) {
    submitIssue.value = submissionFeedback(error, '评审结果')
  } finally {
    generating.value = false
  }
}

onMounted(loadData)
</script>

<template>
  <div class="result-container">
    <div class="header-bar">
      <el-button @click="goBack" text>← 返回仪表盘</el-button>
      <span class="title">评审结果 - {{ compName }}</span>
      <el-button
        v-if="allReviewed && !hasAward"
        :disabled="loading || !!loadIssue"
        type="success"
        @click="handleConfirm"
        style="margin-left: auto"
      >
        确认生成获奖
      </el-button>
      <el-tag v-if="hasAward" type="success" size="large" style="margin-left: auto">获奖名单已生成</el-tag>
    </div>

    <el-dialog
      v-model="dialogOpen" title="确认生成获奖名单" width="min(760px, 94vw)" top="6vh"
      :close-on-click-modal="false" :close-on-press-escape="!generating" :show-close="!generating"
    >
      <el-form :disabled="generating" label-position="top">
        <div class="award-fields">
          <el-form-item label="实际获奖类别" required>
            <el-select v-model="awardCategory" placeholder="请选择类别">
              <el-option v-for="category in awardCategories" :key="category" :label="category" :value="category" />
            </el-select>
          </el-form-item>
          <el-form-item label="实际获奖日期" required>
            <el-date-picker v-model="awardDate" type="date" value-format="YYYY-MM-DD" placeholder="请选择获奖日期" style="width: 100%" />
          </el-form-item>
        </div>
        <div class="award-fields">
          <el-form-item v-for="item in quotas" :key="item.level" :label="item.level + '名额'">
            <el-input-number v-model="item.count" :min="0" :max="resultList.length" :step="1" step-strictly style="width: 100%" />
          </el-form-item>
        </div>
      </el-form>
      <p v-if="quotaError" class="quota-error" role="status">{{ quotaError }}</p>
      <template v-else>
        <p class="preview-title">拟获奖 {{ totalSlots }} 项，共 {{ resultList.length }} 件作品。按赛事配置的奖级顺序分配，每件作品占一个名额。</p>
        <el-table :data="preview" max-height="280" stripe>
          <el-table-column prop="rank" label="排名" width="60" />
          <el-table-column prop="team_name" label="作品 / 团队" min-width="130" />
          <el-table-column prop="track" label="赛道" min-width="100" />
          <el-table-column prop="avg_score" label="平均分" width="80" />
          <el-table-column prop="level" label="拟授奖级" min-width="100" />
        </el-table>
      </template>
      <RequestIssue :issue="submitIssue" :status-to="route.fullPath" />
      <template #footer>
        <el-button :disabled="generating" @click="dialogOpen = false">取消</el-button>
        <el-button type="primary" :disabled="!!quotaError || !awardCategory || !awardDate" :loading="generating" @click="generateAwards">确认生成</el-button>
      </template>
    </el-dialog>

    <div class="result-table" v-loading="loading">
      <RequestIssue :issue="loadIssue" retry @retry="loadData" />
      <el-alert v-if="!loading && !loadIssue && !hasAward && resultList.length && !allReviewed" title="还有作品未完成评审，请核对任务分配及评分。" type="warning" :closable="false" />
      <el-table v-if="resultList.length || (!loading && !loadIssue)" :data="resultList" stripe style="width: 100%">
        <el-table-column prop="rank" label="排名" width="70" align="center" />
        <el-table-column prop="team_name" label="团队名称" min-width="150" align="center" />
        <el-table-column label="成员" min-width="180" align="center">
          <template #default="{ row }">
            {{ (row.members || []).join('、') }}
          </template>
        </el-table-column>
        <el-table-column prop="avg_score" label="平均分" width="100" align="center">
          <template #default="{ row }">
            <span :style="{ color: row.is_abnormal ? '#f56c6c' : '', fontWeight: row.is_abnormal ? '600' : '' }">
              {{ row.avg_score ?? '未评分' }}
            </span>
            <el-tag v-if="row.is_abnormal" type="danger" size="small" style="margin-left: 4px">异常</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="专家打分" min-width="280" align="center">
          <template #default="{ row }">
            <div v-for="(s, idx) in row.scores" :key="idx" class="score-item">
              <span class="expert-name">{{ s.expert_name }}:</span>
              <span class="expert-score">{{ s.score }}</span>
            </div>
          </template>
        </el-table-column>
        <template #empty>
          <el-empty description="暂无评审结果" />
        </template>
      </el-table>
    </div>
  </div>
</template>

<style scoped lang="scss">
.award-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(155px, 1fr));
  gap: 0 16px;
}
.preview-title, .quota-error { margin: 0 0 12px; line-height: 1.6; }
.quota-error { color: var(--el-color-danger); }
.result-container {
  padding: 20px;
  .header-bar {
    margin-bottom: 20px;
    display: flex;
    align-items: center;
    gap: 16px;
    .title {
      font-size: 18px;
      font-weight: 600;
    }
  }
}
.result-table {
  background: #fff;
  padding: 20px;
  border-radius: var(--card-radius);
  box-shadow: var(--card-shadow);
}
.score-item {
  display: inline-block;
  margin: 0 8px;
  .expert-name {
    color: #909399;
    font-size: 12px;
  }
  .expert-score {
    font-weight: 600;
    margin-left: 2px;
  }
}
</style>
