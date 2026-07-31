<template>
  <el-dialog
    :model-value="modelValue"
    :title="title"
    width="520px"
    @update:model-value="$emit('update:modelValue', $event)"
  >
    <div class="application-install-dialog">
      <p class="help-text">{{ helpText }}</p>
      <el-form label-position="top">
        <el-form-item label="目标环境">
          <el-select
            :model-value="environment"
            placeholder="选择环境"
            @update:model-value="$emit('update:environment', $event)"
          >
            <el-option
              v-for="item in environmentOptions"
              :key="item.key"
              :label="item.label"
              :value="item.key"
            />
          </el-select>
        </el-form-item>
        <el-alert
          v-if="environmentSummary"
          type="info"
          :closable="false"
          :title="`命名空间：${environmentSummary.namespace || '未配置'}`"
          :description="environmentSummary.description"
        />
      </el-form>
    </div>
    <template #footer>
      <el-button @click="$emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" :loading="submitting" @click="$emit('confirm')">{{ confirmText }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
defineProps({
  modelValue: { type: Boolean, default: false },
  title: { type: String, default: '' },
  helpText: { type: String, default: '' },
  environment: { type: String, default: '' },
  environmentOptions: { type: Array, default: () => [] },
  environmentSummary: { type: Object, default: null },
  submitting: { type: Boolean, default: false },
  confirmText: { type: String, default: '' }
})

defineEmits(['update:modelValue', 'update:environment', 'confirm'])
</script>
