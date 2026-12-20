<script setup>
defineProps({ state: String })
defineEmits(['retry'])
const labels = { loading: '正在查询申报状态', error: '无法获取申报状态，请重试', closed: '学生获奖申报已关闭，仍可查看已有记录。' }
</script>
<template>
  <el-alert v-if="state !== 'open'" :title="labels[state]" :closable="false" show-icon
    :type="state === 'loading' ? 'info' : 'warning'" style="margin-bottom: 16px" role="status">
    <el-button v-if="state === 'error'" link type="primary" @click="$emit('retry')">重新加载</el-button>
  </el-alert>
</template>
