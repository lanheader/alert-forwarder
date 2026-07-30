<template>
  <div class="page-stack">
    <SectionCard title="筛选条件" description="仅筛选真实告警历史，测试发送记录不在此页面展示。">
      <div class="inline-form">
        <el-form-item label="开始日期">
          <el-input v-model="filters.startDate" type="date" />
        </el-form-item>
        <el-form-item label="结束日期">
          <el-input v-model="filters.endDate" type="date" />
        </el-form-item>
        <el-form-item label="规则名">
          <el-input v-model="filters.alertName" placeholder="按规则名搜索" clearable />
        </el-form-item>
        <el-form-item label="应用">
          <el-input v-model="filters.app" placeholder="按应用搜索" clearable />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="filters.status" clearable placeholder="全部状态">
            <el-option v-for="item in statusOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
          </el-select>
        </el-form-item>
        <el-form-item label="级别">
          <el-select v-model="filters.level" clearable placeholder="全部级别">
            <el-option v-for="item in levelOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
          </el-select>
        </el-form-item>
        <el-form-item label="接收器">
          <el-input v-model="filters.receiver" placeholder="按接收器搜索" clearable />
        </el-form-item>
        <el-form-item label="结果">
          <el-select v-model="filters.result" clearable placeholder="全部结果">
            <el-option v-for="item in resultOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
          </el-select>
        </el-form-item>
      </div>
      <div class="inline-form__actions">
        <el-button @click="resetFilters">重置</el-button>
        <el-button type="primary" :loading="loading" @click="loadData(1)">查询</el-button>
      </div>
    </SectionCard>

    <SectionCard title="真实告警历史" description="支持分页查看当前告警历史，并进入详情查看原始请求与投递结果。">
      <el-empty v-if="!loading && !records.length" :description="emptyState" class="page-empty" />
      <el-table v-else :data="records" border v-loading="loading">
        <el-table-column prop="Time" label="时间" width="180" />
        <el-table-column prop="ConfigName" label="告警配置" min-width="160" show-overflow-tooltip />
        <el-table-column prop="AlertName" label="规则名" min-width="180" show-overflow-tooltip />
        <el-table-column label="级别" width="90">
          <template #default="{ row }">
            <StatusPill :value="row.Level" />
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <StatusPill :value="row.Status" />
          </template>
        </el-table-column>
        <el-table-column prop="App" label="应用" min-width="180" show-overflow-tooltip />
        <el-table-column prop="Instance" label="实例" min-width="180" show-overflow-tooltip />
        <el-table-column label="摘要" min-width="260">
          <template #default="{ row }">
            <div class="table-cell-ellipsis">{{ row.Summary }}</div>
          </template>
        </el-table-column>
        <el-table-column label="渠道" min-width="180">
          <template #default="{ row }">
            <pre class="table-cell-pre">{{ row.Channels }}</pre>
          </template>
        </el-table-column>
        <el-table-column label="结果" min-width="220">
          <template #default="{ row }">
            <pre class="table-cell-pre">{{ row.Result }}</pre>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="100" fixed="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="goDetail(row.ID)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="inline-form__actions" v-if="pagination.TotalItems > 0" style="justify-content: space-between; margin-top: 18px;">
        <div class="page-toolbar__meta">共 {{ pagination.TotalItems }} 条记录，第 {{ currentPage }} / {{ pagination.TotalPages || 1 }} 页</div>
        <el-pagination
          background
          layout="prev, pager, next"
          :current-page="currentPage"
          :page-size="20"
          :total="pagination.TotalItems"
          @current-change="loadData"
        />
      </div>
    </SectionCard>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { apiGet } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import StatusPill from '../../../components/StatusPill.vue'

const router = useRouter()
const loading = ref(false)
const currentPage = ref(1)
const records = ref([])
const emptyState = ref('当前还没有真实告警记录。')
const pagination = ref({
  TotalItems: 0,
  TotalPages: 1
})
const statusOptions = ref([])
const levelOptions = ref([])
const resultOptions = ref([])

const filters = reactive({
  startDate: '',
  endDate: '',
  alertName: '',
  app: '',
  status: '',
  level: '',
  receiver: '',
  result: ''
})

async function loadData(page = currentPage.value) {
  try {
    loading.value = true
    currentPage.value = page
    const payload = await apiGet('/api/web/history', {
      start_date: filters.startDate,
      end_date: filters.endDate,
      alert_name: filters.alertName,
      app: filters.app,
      status: filters.status,
      level: filters.level,
      receiver: filters.receiver,
      result: filters.result,
      alert_page: page
    })
    records.value = payload.Records || []
    emptyState.value = payload.EmptyState || '当前还没有真实告警记录。'
    pagination.value = payload.AlertPagination || { TotalItems: 0, TotalPages: 1 }
    statusOptions.value = payload.Filters?.StatusOptions || []
    levelOptions.value = payload.Filters?.LevelOptions || []
    resultOptions.value = payload.Filters?.ResultOptions || []
  } catch (error) {
    ElMessage.error(error.message || '加载历史失败')
  } finally {
    loading.value = false
  }
}

function resetFilters() {
  filters.startDate = ''
  filters.endDate = ''
  filters.alertName = ''
  filters.app = ''
  filters.status = ''
  filters.level = ''
  filters.receiver = ''
  filters.result = ''
  loadData(1)
}

function goDetail(id) {
  router.push(`/history/${id}`)
}

onMounted(() => loadData(1))
</script>
