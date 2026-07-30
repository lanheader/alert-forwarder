<template>
  <div class="page-stack">
    <SectionCard title="接收器管理" description="告警配置可选择一个或多个接收器；默认接收器用于未单独指定渠道时的兜底发送。">
      <template #extra>
        <el-button type="primary" @click="router.push('/receivers/new')">新增接收器</el-button>
      </template>

      <el-table :data="items" border v-loading="loading" empty-text="暂无接收器，请先新增飞书或邮件接收器">
        <el-table-column prop="name" label="接收器名称" min-width="180" />
        <el-table-column label="类型" width="100">
          <template #default="{ row }">{{ row.type === 'feishu' ? '飞书' : '邮件' }}</template>
        </el-table-column>
        <el-table-column prop="target" label="通知目标" min-width="220" show-overflow-tooltip />
        <el-table-column label="启用状态" width="110">
          <template #default="{ row }"><StatusPill :value="row.enabled ? '已启用' : '已停用'" /></template>
        </el-table-column>
        <el-table-column label="默认兜底" width="110">
          <template #default="{ row }">
            <el-tag v-if="row.default" type="success" effect="plain">默认</el-tag>
            <span v-else class="muted-text">否</span>
          </template>
        </el-table-column>
        <el-table-column prop="timeout" label="超时时间" width="110" />
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="router.push(`/receivers/${encodeURIComponent(row.id)}`)">编辑</el-button>
            <el-button link type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

    </SectionCard>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import StatusPill from '../../../components/StatusPill.vue'

const router = useRouter()
const loading = ref(false)
const items = ref([])

async function loadData() {
  try {
    loading.value = true
    const payload = await apiGet('/api/web/receivers')
    items.value = payload.items || []
  } catch (error) {
    ElMessage.error(error.message || '加载接收器失败')
  } finally {
    loading.value = false
  }
}

async function remove(row) {
  try {
    await ElMessageBox.confirm(`确认删除接收器“${row.name}”吗？`, '删除确认', { type: 'warning' })
    const payload = await apiPost('/api/web/receivers/delete', { id: row.id })
    ElMessage.success(payload.message || '接收器已删除')
    await loadData()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(error.message || '删除接收器失败')
    }
  }
}

onMounted(loadData)
</script>
