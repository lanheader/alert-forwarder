<template>
  <CodeEditorField
    :model-value="formattedContent"
    language="json"
    readonly
    min-height="220px"
    max-height="560px"
    placeholder="暂无 JSON 数据"
  />
</template>

<script setup>
import { computed } from 'vue'
import CodeEditorField from './CodeEditorField.vue'

const props = defineProps({
  content: {
    type: String,
    default: ''
  }
})

const formattedContent = computed(() => {
  const value = String(props.content || '').trim()
  if (!value) return ''
  try {
    return JSON.stringify(JSON.parse(value), null, 2)
  } catch {
    return value
  }
})
</script>
