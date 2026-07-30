<template>
  <el-tag :type="tagType" effect="light" round>{{ label }}</el-tag>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  value: {
    type: String,
    default: ''
  }
})

const normalized = computed(() => String(props.value || '').trim())
const label = computed(() => normalized.value || '-')

const tagType = computed(() => {
  const text = normalized.value
  if (['异常', '严重', 'FIRING', 'CRITICAL', '失败'].includes(text)) {
    return 'danger'
  }
  if (['关注', '警告', 'WARNING'].includes(text)) {
    return 'warning'
  }
  if (['正常', '恢复', 'RESOLVED', '成功'].includes(text)) {
    return 'success'
  }
  return 'info'
})
</script>
