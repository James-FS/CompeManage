<script setup>
import { beijingTime } from './submissionWindow'
defineProps({ state: String, period: Object })
defineEmits(['retry'])
const labels = { loading: '正在查询申报时段', error: '无法获取申报时段，请重试', upcoming: '申报尚未开放', open: '申报开放中', closed: '申报已截止' }
</script>
<template>
  <el-alert v-if="state !== 'unrestricted'" :title="labels[state]" :closable="false" show-icon
    :type="state === 'open' || state === 'loading' ? 'info' : 'warning'" style="margin-bottom: 16px" role="status">
    <template v-if="period">开放时段（北京时间） {{ beijingTime(period.start) }} 至 {{ beijingTime(period.end) }}</template>
    <el-button v-if="state === 'error'" link type="primary" @click="$emit('retry')">重新加载</el-button>
  </el-alert>
</template>
