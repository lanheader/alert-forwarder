<template>
  <div class="page-stack">
    <SectionCard title="发送测试消息" description="直接调用已配置接收器发送测试消息，验证渠道连通性与模板渲染效果。">
      <div v-if="loading && !ready" class="console-loading">
        <el-skeleton :rows="8" animated />
      </div>

      <template v-else>
        <div class="form-grid">
          <el-form-item label="接收器">
            <el-select v-model="form.receiverName" placeholder="请选择接收器">
              <el-option
                v-for="item in receivers"
                :key="item.Name"
                :label="`${item.Name}（${item.Type}）`"
                :value="item.Name"
              />
            </el-select>
            <div class="help-text" v-if="selectedReceiver">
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
            <el-input v-model="form.content" type="textarea" :rows="8" />
          </el-form-item>
        </div>

        <div class="inline-form__actions">
          <el-button type="primary" :loading="sending" @click="sendMessage">发送测试消息</el-button>
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'

const loading = ref(false)
const sending = ref(false)
const ready = ref(false)
const receivers = ref([])
const levelOptions = ref([])
const statusOptions = ref([])

const form = reactive({
  receiverName: '',
  title: '',
  content: '',
  level: 'warning',
  status: 'firing'
})

const selectedReceiver = computed(() => receivers.value.find((item) => item.Name === form.receiverName))

async function loadData() {
  try {
    loading.value = true
    const payload = await apiGet('/api/web/test')
    receivers.value = payload.Receivers || []
    form.receiverName = payload.SelectedReceiver || receivers.value[0]?.Name || ''
    form.title = payload.TitleValue || ''
    form.content = payload.ContentValue || ''
    form.level = (payload.LevelOptions || []).find((item) => item.Selected)?.Value || 'warning'
    form.status = (payload.StatusOptions || []).find((item) => item.Selected)?.Value || 'firing'
    levelOptions.value = payload.LevelOptions || []
    statusOptions.value = payload.StatusOptions || []
    ready.value = true
  } catch (error) {
    ElMessage.error(error.message || '加载测试发送页面失败')
  } finally {
    loading.value = false
  }
}

async function sendMessage() {
  try {
    sending.value = true
    const payload = await apiPost('/api/web/test/send', {
      receiver_name: form.receiverName,
      title: form.title,
      content: form.content,
      level: form.level,
      status: form.status
    })
    ElMessage.success(payload.message || '测试消息已发送')
  } catch (error) {
    ElMessage.error(error.message || '发送测试消息失败')
  } finally {
    sending.value = false
  }
}

onMounted(loadData)
</script>
