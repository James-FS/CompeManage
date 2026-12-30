<script setup>
import { computed } from 'vue'
import api from '@/api'
import { normalizeAwardProofAttachments } from '@/utils/fileAttachments'

const props = defineProps({
  award: { type: Object, required: true },
  current: Array,
})
const proofs = computed(() => normalizeAwardProofAttachments(props.award.proof_urls))
const differences = computed(() => {
  if (!props.current) return []
  const original = new Set(props.award.members.map(m => m.student_id))
  const incoming = new Set(props.current.map(m => m.student_id))
  return [
    ['重合成员', props.current.filter(m => original.has(m.student_id))],
    ['仅本次', props.current.filter(m => !original.has(m.student_id))],
    ['仅原记录', props.award.members.filter(m => !incoming.has(m.student_id))],
  ].filter(([, members]) => members.length)
})
const roster = members => members.map(m => `${m.name}（${m.student_id}）`).join('、')
</script>

<template>
  <div class="award-comparison">
    <div v-if="!current">本次成员　{{ roster(award.members) }}</div>
    <div v-for="[label, members] in differences" :key="label">{{ label }}　{{ roster(members) }}</div>
    <el-button
      v-for="(file, index) in proofs" :key="file.url" type="primary" link
      @click="api.openAttachment(file.url, false, file.name)"
    >查看证明 {{ index + 1 }}</el-button>
    <span v-if="!proofs.length" class="empty-proof">未附证明</span>
  </div>
</template>

<style scoped>
.award-comparison { font-size: 13px; overflow-wrap: anywhere; line-height: 1.6; }
.empty-proof { color: var(--el-text-color-secondary); }
</style>
