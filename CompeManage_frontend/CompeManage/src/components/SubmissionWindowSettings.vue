<script setup>
import { ref } from 'vue'
import { Setting } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { get, put } from '@/utils/request'

const props = defineProps({ endpoint: { type: String, required: true }, title: { type: String, required: true } })
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const enabled = ref(true)
const scheduled = ref(false)
const error = ref('')
const options = { handleErrorLocally: true }

async function open() {
  loading.value = true
  error.value = ''
  try {
    const { data } = await get(props.endpoint, {}, options)
    if (typeof data?.open !== 'boolean') throw new Error()
    enabled.value = data.open
    scheduled.value = data.scheduled
    visible.value = true
  } catch {
    ElMessage.error('无法读取申报设置，请重试')
  } finally {
    loading.value = false
  }
}

async function save() {
  saving.value = true
  error.value = ''
  try {
    await put(props.endpoint, { open: enabled.value }, options)
    visible.value = false
    ElMessage.success(enabled.value ? '学生获奖申报已开启' : '学生获奖申报已关闭')
  } catch (e) {
    error.value = e.response?.data?.message || '未确认保存结果，请重新打开核对'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-button :icon="Setting" :loading="loading" @click="open">{{ title }}</el-button>
  <el-dialog v-model="visible" :title="title" width="min(420px, 94vw)" append-to-body
    :show-close="!saving" :close-on-click-modal="false" :close-on-press-escape="!saving">
    <div class="switch-row">
      <span>允许学生申报获奖</span>
      <el-switch v-model="enabled" :disabled="saving" aria-label="允许学生申报获奖"
        inline-prompt active-text="开" inactive-text="关" :width="52" />
    </div>
    <el-alert v-if="scheduled" title="保存后将取消原有时段，改由开关控制。" type="warning" :closable="false" />
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.switch-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 4px 0;
  color: var(--el-text-color-primary);
}
</style>
