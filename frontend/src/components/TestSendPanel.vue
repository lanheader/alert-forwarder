<template>
  <div class="form-grid">
    <el-form-item label="接收器">
      <el-select v-model="form.receiverName" placeholder="请选择接收器">
        <el-option
          v-for="item in receivers"
          :key="item.ID"
          :label="`${item.Name}（${item.Type === 'feishu' ? '飞书' : '邮件'}）${item.Default ? ' · 默认' : ''}`"
          :value="item.ID"
        />
      </el-select>
      <div v-if="selectedReceiver" class="help-text">
        当前目标：{{ selectedReceiver.Target || '-' }}
      </div>
    </el-form-item>
    <el-form-item label="模拟级别">
      <el-select v-model="form.level">
        <el-option v-for="item in levelOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
      </el-select>
    </el-form-item>
    <el-form-item label="模拟状态">
      <el-select v-model="form.status">
        <el-option v-for="item in statusOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
      </el-select>
    </el-form-item>
    <el-form-item label="消息标题" class="full-width">
      <el-input v-model="form.title" />
    </el-form-item>
    <el-form-item label="消息内容" class="full-width">
      <el-input v-model="form.content" type="textarea" :rows="rows" />
    </el-form-item>
  </div>

  <div class="inline-form__actions">
    <el-button type="primary" :loading="loading" @click="$emit('submit')">{{ submitLabel }}</el-button>
  </div>
</template>

<script setup>
import { computed } from 'vue'

const props = defineProps({
  form: {
    type: Object,
    required: true
  },
  receivers: {
    type: Array,
    default: () => []
  },
  levelOptions: {
    type: Array,
    default: () => []
  },
  statusOptions: {
    type: Array,
    default: () => []
  },
  loading: {
    type: Boolean,
    default: false
  },
  rows: {
    type: Number,
    default: 6
  },
  submitLabel: {
    type: String,
    default: '发送测试消息'
  }
})

defineEmits(['submit'])

const selectedReceiver = computed(() => props.receivers.find((item) => item.ID === props.form.receiverName))
</script>
