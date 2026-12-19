<script setup>
import { ref } from 'vue'
import { Clock } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { get, put } from '@/utils/request'
import { beijingTime } from './submissionWindow'

const props = defineProps({ endpoint: { type: String, required: true }, title: { type: String, required: true } })
const visible = ref(false)
const loading = ref(false)
const saving = ref(false)
const enabled = ref(false)
const start = ref('')
const end = ref('')
const error = ref('')
const options = { handleErrorLocally: true }

async function open() {
  loading.value = true
  error.value = ''
  try {
    const { data } = await get(props.endpoint, {}, options)
    enabled.value = data.status !== 'unrestricted'
    start.value = enabled.value ? beijingTime(data.start) : ''
    end.value = enabled.value ? beijingTime(data.end) : ''
    visible.value = true
  } catch {
    ElMessage.error('无法读取开放时段，请重试')
  } finally {
    loading.value = false
  }
}

const seconds = value => value ? Date.parse(value.replace(' ', 'T') + '+08:00') / 1000 : NaN
async function save() {
  const body = { enabled: enabled.value }
  if (enabled.value) {
    body.start = seconds(start.value)
    body.end = seconds(end.value)
    if (!body.start || !body.end) return error.value = '请选择开始时间和截止时间'
    if (body.end <= body.start) return error.value = '截止时间必须晚于开始时间'
  }
  saving.value = true
  error.value = ''
  try {
    await put(props.endpoint, body, options)
    visible.value = false
    ElMessage.success('开放时段已保存')
  } catch (e) {
    error.value = e.response?.data?.message || '未确认保存结果，请重新打开核对'
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-button :icon="Clock" :loading="loading" @click="open">{{ title }}</el-button>
  <el-dialog v-model="visible" :title="title" width="min(460px, 94vw)" append-to-body
    :show-close="!saving" :close-on-click-modal="false" :close-on-press-escape="!saving">
    <el-form label-position="top" :disabled="saving">
      <el-form-item label="开放方式">
        <el-radio-group v-model="enabled" @change="error = ''">
          <el-radio-button :value="false">不限时段</el-radio-button>
          <el-radio-button :value="true">指定时段</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <template v-if="enabled">
        <el-form-item label="开始时间（北京时间）" required>
          <el-date-picker v-model="start" type="datetime" value-format="YYYY-MM-DD HH:mm:ss"
            placeholder="请选择开始时间" style="width: 100%" @change="error = ''" />
        </el-form-item>
        <el-form-item label="截止时间（北京时间）" required>
          <el-date-picker v-model="end" type="datetime" value-format="YYYY-MM-DD HH:mm:ss"
            placeholder="请选择截止时间" style="width: 100%" @change="error = ''" />
        </el-form-item>
      </template>
      <slot />
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="saving" @click="save">保存</el-button>
    </template>
  </el-dialog>
</template>
