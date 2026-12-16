<script setup>
import { reactive, ref, computed } from 'vue'
import { useRoute } from 'vue-router'
import { ChatDotRound } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import api from '@/api'
import FileUploadField from './FileUploadField.vue'

const route = useRoute()
const modules = {
  home: '首页', competition: '赛事管理', register: '报名管理', award: '获奖管理',
  review: '专家评审', summary: '赛事总结', statistics: '数据统计', permission: '权限管理',
  notice: '通知公告', feedback: '系统反馈', login: '登录与账号', other: '其他 / 不确定',
}
const visible = ref(false)
const saving = ref(false)
const form = ref()
const files = ref([])
const error = ref('')
const draft = reactive({ module: '', location: '', description: '' })
const ready = computed(() => files.value.every(file => file.url))
const rules = {
  module: [{ required: true, message: '请选择涉及模块' }],
  description: [{ required: true, whitespace: true, message: '请填写详细说明' }],
}

function open() {
  if (!draft.module) {
    draft.module = modules[route.path.split('/')[1]] || modules.other
    draft.location = route.meta.title || ''
  }
  visible.value = true
}

async function submit() {
  if (saving.value || !ready.value || !(await form.value.validate().catch(() => false))) return
  saving.value = true
  error.value = ''
  try {
    await api.submitFeedback({ ...draft, images: files.value.map(file => file.url) })
    ElMessage.success('反馈已提交,等待运维人员处理')
    visible.value = false
    files.value = []
    Object.assign(draft, { module: '', location: '', description: '' })
    form.value.clearValidate()
  } catch (e) {
    error.value = e.response?.data?.message || (e.response ? '提交失败，请稍后重试' : '未收到提交结果，请检查网络后再试')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-button class="feedback-trigger" type="primary" round :icon="ChatDotRound" @click="open">反馈</el-button>
  <el-dialog v-model="visible" title="反馈" width="min(560px, 94vw)" class="feedback-panel"
    append-to-body :close-on-click-modal="false" :show-close="!saving" :close-on-press-escape="!saving">
    <el-form ref="form" :model="draft" :rules="rules" label-position="top" :disabled="saving">
      <el-form-item label="涉及模块" prop="module">
        <el-select v-model="draft.module">
          <el-option v-for="name in modules" :key="name" :label="name" :value="name" />
        </el-select>
      </el-form-item>
      <el-form-item label="具体位置" prop="location">
        <el-input v-model="draft.location" maxlength="255" placeholder="例如，统一导入获奖名单 → 上传后的预览表格" />
      </el-form-item>
      <el-form-item label="详细说明" prop="description">
        <el-input v-model="draft.description" type="textarea" :rows="4" maxlength="4000" show-word-limit
          placeholder="请描述你遇到的问题或希望改进的地方" />
      </el-form-item>
      <FileUploadField v-model="files" class="feedback-upload" business-type="feedback" button-text="点击选择或拖入图片和文件（选填）"
        auto-upload :disabled="saving" @preview="file => api.openAttachment(file.url, true, file.name)" />
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">收起</el-button>
      <el-button type="primary" :loading="saving" :disabled="!ready" @click="submit">提交反馈</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.feedback-upload :deep(.file-upload-field__dropzone) {
  position: relative;
  min-height: 144px;
  background: #f8fafc;
}
.feedback-upload :deep(.file-upload-field__trigger) {
  color: var(--el-color-primary);
  font-weight: 500;
}
.feedback-upload :deep(.file-upload-field__trigger)::after {
  content: '';
  position: absolute;
  inset: 0;
}
.feedback-trigger {
  position: fixed;
  right: 20px;
  bottom: 18px;
  z-index: 100;
  box-shadow: 0 3px 12px rgb(0 0 0 / 14%);
}
:global(.el-dialog.feedback-panel) {
  margin: 0;
  position: absolute;
  right: min(20px, 3vw);
  bottom: 18px;
  max-height: calc(100dvh - 36px);
  overflow-y: auto;
  border-radius: 12px;
  padding: 20px;
}
</style>
