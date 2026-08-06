<template>
  <div class="form-grid">
    <el-form-item label="地址" class="full-width">
      <el-input v-model="state.url" placeholder="https://..." />
    </el-form-item>
    <el-form-item label="超时时间">
      <el-input v-model="state.timeout" placeholder="5s" />
    </el-form-item>
    <el-form-item :label="caLabel" :class="{ 'full-width': caMultiline }">
      <el-input
        v-model="state.caFile"
        :type="caMultiline ? 'textarea' : 'text'"
        :rows="caMultiline ? 7 : undefined"
        :placeholder="caPlaceholder"
      />
    </el-form-item>
    <el-form-item label="Bearer Token" class="full-width">
      <el-input
        v-model="state.bearerToken"
        type="textarea"
        :rows="4"
        placeholder="如果需要访问认证，请填写 Token"
      />
    </el-form-item>
    <el-form-item label="跳过 TLS 校验" class="full-width">
      <el-switch v-model="state.insecureSkipVerify" active-text="已开启" inactive-text="已关闭" />
    </el-form-item>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  modelValue: {
    type: Object,
    required: true
  },
  caLabel: {
    type: String,
    default: 'CA 文件路径'
  },
  caPlaceholder: {
    type: String,
    default: '/path/to/ca.crt'
  },
  caMultiline: {
    type: Boolean,
    default: false
  }
})

const emit = defineEmits(['update:modelValue'])

const state = computed({
  get() {
    return props.modelValue
  },
  set(value) {
    emit('update:modelValue', value)
  }
})
</script>
