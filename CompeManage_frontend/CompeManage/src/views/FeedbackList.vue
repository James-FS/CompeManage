<script setup>
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Document, Picture, View } from '@element-plus/icons-vue'
import { ref, onMounted, computed } from 'vue'
import dayjs from 'dayjs'
import api from '@/api'

const route = useRoute()
const manage = computed(() => route.name === 'FeedbackManage')
const statuses = { pending: '待处理', processing: '处理中', resolved: '已解决' }
const filter = ref('')
const status = ref('')
const note = ref('')
const saving = ref(false)
const rows = ref([])

function open(row) {
  selected.value = row
  status.value = row.status
  note.value = row.note || ''
}

function filename(url) {
  const name = url.split('/').pop().slice(33)
  try { return decodeURIComponent(name) } catch { return name }
}
const isImage = url => /\.(png|jpe?g|webp)$/i.test(filename(url))

async function save() {
  if (saving.value || !selected.value) return
  saving.value = true
  try {
    const { id, revision } = selected.value
    await api.handleFeedback(id, { status: status.value, note: note.value, revision })
    selected.value = null
    ElMessage.success('处理结果已保存')
    await load(filter.value ? 1 : page.value)
  } catch (e) {
    ElMessage.error(e.response?.data?.message || '保存失败，请稍后重试')
  } finally {
    saving.value = false
  }
}
const total = ref(0)
const page = ref(1)
const loading = ref(false)
const error = ref('')
const selected = ref(null)
const dateText = row => dayjs(row.create_time).format('YYYY-MM-DD HH:mm')

async function load(next = 1) {
  if (loading.value) return
  loading.value = true
  error.value = ''
  try {
    const { data } = await api.listFeedback(next, filter.value)
    rows.value = data.list
    total.value = data.total
    page.value = next
  } catch (e) {
    error.value = e.response?.data?.message || '反馈加载失败，请重试'
  } finally {
    loading.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <el-card shadow="never">
    <template #header>
      <div class="heading">
        <strong>{{ manage ? '反馈处理' : '系统反馈' }}（{{ total }}）</strong>
        <el-select v-model="filter" style="width: 140px; margin-left: auto" :disabled="loading" @change="load(1)">
          <el-option label="全部状态" value="" />
          <el-option v-for="(label, key) in statuses" :key="key" :label="label" :value="key" />
        </el-select>
        <el-button :loading="loading" @click="load(page)">刷新</el-button>
      </div>
    </template>
    <el-alert v-if="error" type="error" :title="error" :closable="false" />
    <el-table v-else v-loading="loading" :data="rows" border empty-text="暂无反馈">
      <el-table-column label="提交时间" width="166" :formatter="dateText" />
      <el-table-column label="提交人" prop="realname" width="124" show-overflow-tooltip />
      <el-table-column label="涉及模块" prop="module" width="130" />
      <el-table-column label="具体位置" prop="location" min-width="160" show-overflow-tooltip />
      <el-table-column label="详细说明" prop="description" min-width="200" show-overflow-tooltip />
      <el-table-column label="处理状态" width="100">
        <template #default="{ row }">{{ statuses[row.status] }}</template>
      </el-table-column>
      <el-table-column label="附件" width="75">
        <template #default="{ row }">{{ row.images?.length || 0 }} 个</template>
      </el-table-column>
      <el-table-column label="操作" fixed="right" width="100">
        <template #default="{ row }">
          <el-button link type="primary" @click="open(row)">{{ manage ? '查看处理' : '查看详情' }}</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-pagination v-if="total > 20" :current-page="page" :page-size="20" :total="total" :disabled="loading"
      layout="total, prev, pager, next" @current-change="load" />
  </el-card>
  <el-dialog :model-value="!!selected" :title="manage ? '反馈处理' : '反馈详情'" :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving" width="min(640px, 94vw)" @close="selected = null">
    <el-descriptions v-if="selected" :column="1" border class="detail">
      <el-descriptions-item label="提交人">{{ selected.realname }} {{ selected.username }} {{ selected.college }}</el-descriptions-item>
      <el-descriptions-item label="提交时间">{{ dateText(selected) }}</el-descriptions-item>
      <el-descriptions-item label="涉及位置">{{ selected.module }}<template v-if="selected.location"> → {{ selected.location }}</template></el-descriptions-item>
      <el-descriptions-item label="详细说明"><span class="description">{{ selected.description }}</span></el-descriptions-item>
      <el-descriptions-item v-if="selected.images?.length" :label="`附件（${selected.images.length}）`">
        <ul class="attachments">
          <li v-for="url in selected.images" :key="url" class="attachment">
            <el-icon class="file-icon" aria-hidden="true"><Picture v-if="isImage(url)" /><Document v-else /></el-icon>
            <button type="button" class="file-name" :aria-label="'下载 ' + filename(url)"
              @click="api.openAttachment(url, false, filename(url))">{{ filename(url) }}</button>
            <el-button v-if="isImage(url)" link type="primary" :icon="View" :aria-label="'预览 ' + filename(url)"
              @click="api.openAttachment(url, true)">预览</el-button>
          </li>
        </ul>
      </el-descriptions-item>
      <el-descriptions-item label="处理状态">{{ statuses[selected.status] }}</el-descriptions-item>
      <el-descriptions-item v-if="selected.handled_at" label="最近处理">
        {{ selected.handler }} · {{ dayjs(selected.handled_at).format('YYYY-MM-DD HH:mm') }}
      </el-descriptions-item>
      <el-descriptions-item v-if="selected.note" label="处理说明"><span class="description">{{ selected.note }}</span></el-descriptions-item>
    </el-descriptions>
    <el-form v-if="manage && selected" label-position="top" :disabled="saving" style="margin-top: 16px">
      <el-form-item label="更新状态">
        <el-radio-group v-model="status">
          <el-radio-button v-for="(label, key) in statuses" :key="key" :value="key">{{ label }}</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item label="处理说明">
        <el-input v-model="note" type="textarea" :rows="3" maxlength="2000" show-word-limit placeholder="记录处理进展或解决办法（选填）" />
      </el-form-item>
      <el-button type="primary" :loading="saving" @click="save">保存处理结果</el-button>
    </el-form>
  </el-dialog>
</template>

<style scoped>
.detail :deep(.el-descriptions__table) { table-layout: fixed; }
.attachments { list-style: none; padding: 0; margin: -4px 0; }
.attachment {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 10px 0;
}
.attachment + .attachment { border-top: 1px solid var(--el-border-color-lighter); }
.file-icon {
  width: 30px;
  height: 34px;
  border-radius: 6px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font-size: 18px;
}
.file-name {
  justify-self: start;
  max-width: 100%;
  padding: 4px 0;
  border: 0;
  background: none;
  color: #1668c7;
  font: inherit;
  line-height: 1.5;
  text-align: left;
  overflow-wrap: anywhere;
  cursor: pointer;
}
.file-name:hover, .file-name:focus-visible { text-decoration: underline; }
@media (max-width: 540px) {
  .detail :deep(.el-descriptions__label) { width: 80px; padding-inline: 6px; }
  .attachment { grid-template-columns: minmax(0, 1fr) auto; gap: 6px; }
  .file-icon { display: none; }
}
.heading { display: flex; gap: 12px; flex-wrap: wrap; align-items: center; justify-content: space-between; }
.el-pagination { margin-top: 16px; justify-content: flex-end; }
.detail :deep(.el-descriptions__label) { width: 96px; }
.detail :deep(.el-descriptions__content) { overflow-wrap: anywhere; }
.description { white-space: pre-wrap; }
</style>
