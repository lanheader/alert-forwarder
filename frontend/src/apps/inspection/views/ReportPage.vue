<template>
  <div class="page-stack">
    <SectionCard title="巡检范围" description="选择目标命名空间和统计周期，页面与导出报告使用同一份实时巡检数据。">
      <el-form label-position="top" class="inline-form" size="small">
        <el-form-item label="命名空间">
          <el-select v-model="filters.namespace" placeholder="请选择命名空间" clearable filterable>
            <el-option v-for="item in namespaceOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
          </el-select>
        </el-form-item>
        <el-form-item label="开始日期"><el-input v-model="filters.startDate" type="date" /></el-form-item>
        <el-form-item label="结束日期"><el-input v-model="filters.endDate" type="date" /></el-form-item>
      </el-form>
      <div class="inline-form__actions">
        <el-button @click="resetFilters">重置</el-button>
        <el-button :loading="loading" @click="exportReport('json')">导出 JSON</el-button>
        <el-button :loading="loading" @click="exportReport('markdown')">导出 Markdown</el-button>
        <el-button type="primary" :loading="loading" @click="loadData">生成报告</el-button>
      </div>
    </SectionCard>

    <div v-if="loading && !viewModel" class="console-loading"><el-skeleton :rows="10" animated /></div>

    <template v-else-if="viewModel">
      <div class="dashboard-grid dashboard-grid--cards">
        <el-card v-for="card in viewModel.SummaryCards" :key="card.Label" class="summary-card" :class="summaryToneClass(card.Tone)">
          <span>{{ card.Label }}</span><strong>{{ card.Value }}</strong>
        </el-card>
      </div>

      <SectionCard title="巡检概览" description="报告结论、统计范围和需要优先处理的问题。">
        <el-descriptions :column="3" border size="small">
          <el-descriptions-item label="报告编号">{{ viewModel.ReportID || '-' }}</el-descriptions-item>
          <el-descriptions-item label="集群">{{ viewModel.ClusterName || '-' }}</el-descriptions-item>
          <el-descriptions-item label="目标命名空间">{{ viewModel.Namespace || '-' }}</el-descriptions-item>
          <el-descriptions-item label="总体状态"><StatusPill :value="viewModel.OverallStatus" /></el-descriptions-item>
          <el-descriptions-item label="生成时间">{{ viewModel.GeneratedAt }}</el-descriptions-item>
          <el-descriptions-item label="统计周期">{{ viewModel.PeriodStart }} 至 {{ viewModel.PeriodEnd }}</el-descriptions-item>
        </el-descriptions>
        <div class="overview-grid">
          <div>
            <h3 class="subsection-title">结论摘要</h3>
            <el-empty v-if="!viewModel.Summary?.length" description="暂无摘要" class="page-empty" />
            <ul v-else class="plain-list"><li v-for="item in viewModel.Summary" :key="item">{{ item }}</li></ul>
          </div>
          <div>
            <h3 class="subsection-title">重点问题</h3>
            <el-empty v-if="!viewModel.Issues?.length" description="本次巡检未发现重点问题" class="page-empty" />
            <el-table v-else :data="viewModel.Issues" border size="small" max-height="260">
              <el-table-column prop="Title" label="问题" min-width="180" show-overflow-tooltip />
              <el-table-column prop="ImpactScope" label="影响范围" min-width="160" show-overflow-tooltip />
              <el-table-column label="状态" width="90"><template #default="{ row }"><StatusPill :value="row.Status" /></template></el-table-column>
              <el-table-column prop="Advice" label="处理建议" min-width="220" show-overflow-tooltip />
            </el-table>
          </div>
        </div>
      </SectionCard>

      <SectionCard title="一、集群组件与节点" description="检查 Kubernetes 节点、系统组件和监控组件的状态、重启、资源使用及存储情况。">
        <h3 class="subsection-title">节点资源</h3>
        <el-empty v-if="!viewModel.Nodes?.length" description="暂无节点数据" class="page-empty" />
        <el-table v-else :data="viewModel.Nodes" border size="small" table-layout="fixed">
          <el-table-column prop="Name" label="节点" fixed="left" min-width="150" />
          <el-table-column label="状态" width="90"><template #default="{ row }"><StatusPill :value="row.Status" /></template></el-table-column>
          <el-table-column prop="KubeletVersion" label="Kubelet" width="145" />
          <el-table-column prop="PodCount" label="Pod 数" width="80" align="center" />
          <el-table-column prop="Uptime" label="运行时长" width="110" />
          <el-table-column label="CPU"><template #default="{ row }"><div class="multi-line-cell">{{ row.CPU }}</div></template></el-table-column>
          <el-table-column label="内存" min-width="180"><template #default="{ row }"><div class="multi-line-cell">{{ row.Memory }}</div></template></el-table-column>
          <el-table-column label="磁盘" min-width="180"><template #default="{ row }"><div class="multi-line-cell">{{ row.Disk }}</div></template></el-table-column>
        </el-table>

        <h3 class="subsection-title subsection-title--spaced">集群组件</h3>
        <ReportWorkloadTable :rows="viewModel.ClusterComponents" name-label="组件" />

        <el-collapse class="report-collapse">
          <el-collapse-item title="查看集群整体检查、资源概览和组件端点探测" name="cluster-details">
            <h3 class="subsection-title">集群检查项</h3>
            <el-table :data="viewModel.ClusterChecks" border size="small">
              <el-table-column prop="Item" label="检查项" min-width="160" />
              <el-table-column label="状态" width="90"><template #default="{ row }"><StatusPill :value="row.Status" /></template></el-table-column>
              <el-table-column prop="Summary" label="说明" min-width="260" show-overflow-tooltip />
              <el-table-column prop="Source" label="来源" width="110" />
            </el-table>
            <h3 class="subsection-title subsection-title--spaced">资源概览</h3>
            <el-table :data="viewModel.ResourceMetrics" border size="small">
              <el-table-column prop="Item" label="指标" min-width="150" />
              <el-table-column prop="Current" label="当前值" width="110" />
              <el-table-column prop="Threshold" label="参考阈值" width="140" />
              <el-table-column label="状态" width="90"><template #default="{ row }"><StatusPill :value="row.Status" /></template></el-table-column>
              <el-table-column prop="Note" label="说明" min-width="260" show-overflow-tooltip />
            </el-table>
            <h3 class="subsection-title subsection-title--spaced">端点探测</h3>
            <el-table :data="viewModel.Monitoring" border size="small">
              <el-table-column prop="Name" label="组件" min-width="160" />
              <el-table-column label="状态" width="90"><template #default="{ row }"><StatusPill :value="row.Status" /></template></el-table-column>
              <el-table-column prop="Summary" label="说明" min-width="260" show-overflow-tooltip />
              <el-table-column prop="Source" label="来源" width="110" />
            </el-table>
          </el-collapse-item>
        </el-collapse>
      </SectionCard>

      <SectionCard title="二、中间件" description="检查中间件副本、重启时间与原因、稳定运行时长、CPU/内存配置及实际使用量，并在挂载存储时显示 PVC 使用率。">
        <ReportWorkloadTable :rows="viewModel.Middleware" name-label="中间件" />
      </SectionCard>

      <SectionCard title="三、微服务" description="检查目标命名空间内微服务的副本、重启、运行时长、资源配置、实时使用量和存储状态。">
        <ReportWorkloadTable :rows="viewModel.Microservices" name-label="微服务" />
      </SectionCard>

      <SectionCard title="告警与日志附录" description="用于补充巡检周期内的告警趋势、重点告警和近期错误日志。">
        <el-collapse>
          <el-collapse-item title="查看重点告警与高频规则" name="alerts">
            <div class="overview-grid">
              <el-table :data="viewModel.TopRules" border size="small">
                <el-table-column prop="RuleName" label="高频告警规则" min-width="200" /><el-table-column prop="Count" label="次数" width="80" />
              </el-table>
              <el-table :data="viewModel.HighlightedAlerts" border size="small">
                <el-table-column prop="AlertName" label="告警" min-width="160" /><el-table-column prop="Scope" label="影响范围" min-width="180" show-overflow-tooltip />
                <el-table-column prop="Summary" label="摘要" min-width="220" show-overflow-tooltip />
              </el-table>
            </div>
          </el-collapse-item>
          <el-collapse-item title="查看近期错误日志" name="logs">
            <el-table :data="viewModel.RecentLogs" border size="small">
              <el-table-column prop="Time" label="时间" width="180" /><el-table-column prop="Labels" label="标签" min-width="220" show-overflow-tooltip />
              <el-table-column prop="Message" label="日志内容" min-width="320" show-overflow-tooltip />
            </el-table>
          </el-collapse-item>
        </el-collapse>
      </SectionCard>
    </template>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiGet, buildExportURL } from '../../../api/client'
import ReportWorkloadTable from '../../../components/ReportWorkloadTable.vue'
import SectionCard from '../../../components/SectionCard.vue'
import StatusPill from '../../../components/StatusPill.vue'

const loading = ref(false)
const viewModel = ref(null)
const namespaceOptions = ref([])
const filters = reactive({ namespace: '', startDate: '', endDate: '' })

function summaryToneClass(tone) {
  return { success: 'summary-card--success', warning: 'summary-card--warning', danger: 'summary-card--danger' }[tone] || 'summary-card--info'
}

async function loadData() {
  try {
    loading.value = true
    const payload = await apiGet('/api/web/report', { namespace: filters.namespace, start_date: filters.startDate, end_date: filters.endDate })
    viewModel.value = payload
    namespaceOptions.value = payload.Filters?.NamespaceOptions || []
    if (!filters.namespace && payload.Filters?.Namespace) filters.namespace = payload.Filters.Namespace
  } catch (error) {
    ElMessage.error(error.message || '加载巡检报告失败')
  } finally {
    loading.value = false
  }
}

function resetFilters() {
  filters.namespace = ''
  filters.startDate = ''
  filters.endDate = ''
  loadData()
}

function exportReport(format) {
  window.location.href = buildExportURL('/api/web/report/export', { namespace: filters.namespace, start_date: filters.startDate, end_date: filters.endDate, format })
}

onMounted(loadData)
</script>

<style scoped>
.overview-grid { display: grid; grid-template-columns: minmax(0, .8fr) minmax(0, 1.2fr); gap: 24px; margin-top: 18px; }
.subsection-title { margin: 0 0 12px; color: var(--el-text-color-primary); font-size: 14px; font-weight: 600; }
.subsection-title--spaced { margin-top: 24px; }
.plain-list { margin: 0; padding-left: 20px; color: var(--el-text-color-regular); line-height: 1.9; }
.multi-line-cell { white-space: pre-line; line-height: 1.6; }
.report-collapse { margin-top: 22px; }
@media (max-width: 900px) { .overview-grid { grid-template-columns: 1fr; } }
</style>
