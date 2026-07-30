<template>
  <div class="page-stack">
    <SectionCard title="告警配置列表" description="默认配置作为兜底规则，命名空间配置可独立选择模板、颜色和通知接收器。">
      <template #extra>
        <div class="filter-row">
          <el-button @click="router.push('/template/default')">默认配置</el-button>
          <el-button type="primary" @click="router.push('/template/profile/new')">新增告警配置</el-button>
        </div>
      </template>

      <el-table :data="sortedRows" border v-loading="loading">
        <el-table-column prop="Name" label="配置名称" min-width="200" />
        <el-table-column prop="Priority" label="优先级" width="90">
          <template #default="{ row }">{{ row.IsDefault ? '兜底' : row.Priority }}</template>
        </el-table-column>
        <el-table-column prop="Namespace" label="命名空间" min-width="160" />
        <el-table-column label="启用状态" width="110">
          <template #default="{ row }">
            <StatusPill :value="row.Enabled ? '已启用' : '已停用'" />
          </template>
        </el-table-column>
        <el-table-column prop="HitCount" label="命中次数" width="100" />
        <el-table-column prop="TitlePrefix" label="标题前缀" min-width="180" show-overflow-tooltip />
        <el-table-column prop="DeliverySummary" label="投递覆盖" min-width="220" show-overflow-tooltip />
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <div class="filter-row">
              <el-button link type="primary" @click="openDetail(row)">编辑</el-button>
              <el-button link @click="openTestDialog(row)">测试发送</el-button>
              <el-button v-if="!row.IsDefault" link type="danger" @click="deleteProfile(row)">删除</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>
    </SectionCard>

    <el-dialog v-model="testDialog.visible" :title="`测试发送 - ${testDialog.name || '告警配置'}`" width="720px">
      <TestSendPanel
        :form="testForm"
        :receivers="receivers"
        :level-options="levelOptions"
        :status-options="statusOptions"
        :loading="sending"
        submit-label="发送测试消息"
        @submit="sendTestMessage"
      />
    </el-dialog>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import StatusPill from '../../../components/StatusPill.vue'
import TestSendPanel from '../../../components/TestSendPanel.vue'

const router = useRouter()
const loading = ref(false)
const sending = ref(false)
const rows = ref([])
const sortedRows = computed(() => [...rows.value].sort((left, right) => {
  if (left.IsDefault !== right.IsDefault) {
    return left.IsDefault ? 1 : -1
  }
  return Number(right.Priority || 0) - Number(left.Priority || 0)
}))
const receivers = ref([])
const levelOptions = ref([])
const statusOptions = ref([])
const testDialog = reactive({
  visible: false,
  configId: '',
  name: ''
})
const testForm = reactive({
  receiverName: '',
  title: '',
  content: '',
  level: 'warning',
  status: 'firing'
})

function resetTestForm(payload) {
  receivers.value = payload.Receivers || []
    testForm.receiverName = payload.SelectedReceiver || receivers.value[0]?.ID || ''
  testForm.title = payload.TitleValue || ''
  testForm.content = payload.ContentValue || ''
  testForm.level = (payload.LevelOptions || []).find((item) => item.Selected)?.Value || 'warning'
  testForm.status = (payload.StatusOptions || []).find((item) => item.Selected)?.Value || 'firing'
  levelOptions.value = payload.LevelOptions || []
  statusOptions.value = payload.StatusOptions || []
}

async function loadData() {
  try {
    loading.value = true
    const [templatePayload, testPayload] = await Promise.all([
      apiGet('/api/web/template'),
      apiGet('/api/web/test')
    ])
    rows.value = templatePayload.Rows || []
    resetTestForm(testPayload)
  } catch (error) {
    ElMessage.error(error.message || '加载告警配置失败')
  } finally {
    loading.value = false
  }
}

function openDetail(row) {
  if (row.IsDefault) {
    router.push('/template/default')
    return
  }
  router.push(`/template/profile/${row.Index}`)
}

function openTestDialog(row) {
  testDialog.visible = true
  testDialog.configId = row.ConfigID
  testDialog.name = row.Name
}

async function sendTestMessage() {
  try {
    sending.value = true
    const payload = await apiPost('/api/web/test/send', {
      config_id: testDialog.configId,
      receiver_name: testForm.receiverName,
      title: testForm.title,
      content: testForm.content,
      level: testForm.level,
      status: testForm.status
    })
    ElMessage.success(payload.message || '测试消息已发送')
    testDialog.visible = false
  } catch (error) {
    ElMessage.error(error.message || '发送测试消息失败')
  } finally {
    sending.value = false
  }
}

async function deleteProfile(row) {
  try {
    await ElMessageBox.confirm(`确认删除告警配置“${row.Name}”吗？`, '删除确认', {
      type: 'warning'
    })
    const payload = await apiPost('/api/web/template/profile/delete', {
      index: row.Index
    })
    ElMessage.success(payload.message || '告警配置已删除')
    await loadData()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(error.message || '删除告警配置失败')
    }
  }
}

onMounted(loadData)
</script>
