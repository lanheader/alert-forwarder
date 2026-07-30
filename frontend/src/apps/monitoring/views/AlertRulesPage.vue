<template>
  <div class="page-stack">
    <SectionCard :title="`${sourceLabel}告警规则`" :description="`通过规则模板和表单生成 ${queryLanguage}，或直接维护规则 YAML。保存后将在 30 秒内自动加载。`">
      <template #extra>
        <div class="filter-row">
          <el-radio-group v-model="ruleSource" @change="changeRuleSource">
            <el-radio-button value="victoria_metrics">VictoriaMetrics</el-radio-button>
            <el-radio-button value="loki">Loki</el-radio-button>
          </el-radio-group>
          <el-radio-group v-model="modeSelection" @change="changeMode">
            <el-radio-button value="form">表单模式</el-radio-button>
            <el-radio-button value="yaml">YAML 模式</el-radio-button>
          </el-radio-group>
          <el-button :loading="previewing" @click="previewRules">预览结果</el-button>
          <el-button type="primary" :loading="saving" @click="saveConfig">保存并生效</el-button>
        </div>
      </template>

      <div v-if="loading || !config" class="console-loading">
        <el-skeleton :rows="12" animated />
      </div>

      <template v-else-if="modeSelection === 'form'">
        <el-form v-if="ruleSource === 'loki'" label-position="top">
          <div class="form-grid monitoring-form-grid">
            <el-form-item label="规则计算间隔">
              <el-input v-model="currentRuleSpec.evaluation_interval" placeholder="30s" />
            </el-form-item>
            <el-form-item label="规则同步间隔">
              <el-input v-model="currentRuleSpec.poll_interval" placeholder="30s" />
            </el-form-item>
          </div>
        </el-form>
        <el-form v-else label-position="top">
          <div class="form-grid monitoring-form-grid">
            <el-form-item label="vmalert 默认计算间隔">
              <el-input v-model="currentRuleSpec.evaluation_interval" placeholder="15s" />
            </el-form-item>
          </div>
        </el-form>
        <div class="table-toolbar">
          <div>
            <strong>{{ enabledRuleCount }} 条已启用规则</strong>
			<span>规则按组计算，发布前会检查名称、时长和 {{ queryLanguage }} 是否完整。</span>
          </div>
          <el-button type="primary" @click="addGroup">新增规则组</el-button>
        </div>

        <el-collapse v-model="expandedGroups" class="rule-groups">
          <el-collapse-item v-for="(group, groupIndex) in currentRuleSpec.rule_groups" :key="group.id" :name="group.id">
            <template #title>
              <div class="rule-group-title" @click.stop>
                <div>
                  <strong>{{ group.name }}</strong>
                  <span>{{ (group.rules || []).length }} 条规则 · {{ group.interval || '使用全局间隔' }}</span>
                </div>
                <div class="filter-row">
                  <el-switch v-model="group.enabled" @click.stop />
                  <el-button link type="primary" @click.stop="openRuleDialog(groupIndex)">新增规则</el-button>
                  <el-button link @click.stop="editGroup(group, groupIndex)">编辑组</el-button>
                  <el-button link type="danger" @click.stop="removeGroup(groupIndex)">删除组</el-button>
                </div>
              </div>
            </template>

            <el-table :data="group.rules || []" border>
              <el-table-column prop="name" label="规则名称" min-width="220" />
              <el-table-column prop="severity" label="级别" width="100">
                <template #default="{ row }">
                  <el-tag :type="severityType(row.severity)">{{ severityText(row.severity) }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column prop="for" label="持续时间" width="110" />
              <el-table-column prop="summary" label="告警摘要" min-width="260" show-overflow-tooltip />
              <el-table-column prop="expr" :label="queryLanguage" min-width="280" show-overflow-tooltip />
              <el-table-column label="状态" width="90">
                <template #default="{ row }">
                  <el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag>
                </template>
              </el-table-column>
              <el-table-column label="操作" width="140" fixed="right">
                <template #default="{ row, $index }">
                  <el-button link type="primary" @click="openRuleDialog(groupIndex, row, $index)">编辑</el-button>
                  <el-button link type="danger" @click="removeRule(groupIndex, $index)">删除</el-button>
                </template>
              </el-table-column>
            </el-table>
          </el-collapse-item>
        </el-collapse>
      </template>

      <template v-else>
        <el-alert title="YAML 模式会直接作为规则文件发布；切换回表单模式时会自动解析当前 YAML，并用解析结果更新表单规则。" type="info" show-icon :closable="false" />
        <div class="inline-form__actions">
          <el-button :loading="importingRules" @click="importRulesToForm">解析 YAML 到表单</el-button>
        </div>
        <CodeEditorField
          v-model="currentRuleSpec.raw_rules_yaml"
          class="yaml-editor section-gap"
          language="yaml"
          min-height="600px"
          max-height="820px"
          placeholder="直接编辑规则 YAML"
        />
      </template>
    </SectionCard>

    <el-dialog v-model="ruleDialogVisible" :title="editingRuleIndex >= 0 ? '编辑告警规则' : '新增告警规则'" width="960px" destroy-on-close>
      <el-form label-position="top">
        <div class="form-grid monitoring-form-grid">
          <el-form-item label="规则模板" class="full-width">
            <el-select v-model="selectedTemplate" clearable placeholder="可选，选择后自动填充表单" @change="applyTemplate">
              <el-option-group v-for="group in activeRuleTemplates" :key="group.label" :label="group.label">
                <el-option v-for="item in group.items" :key="item.key" :label="item.label" :value="item.key" />
              </el-option-group>
            </el-select>
          </el-form-item>
          <el-form-item label="规则名称">
            <el-input v-model="ruleForm.name" placeholder="ServiceHttp5xxHighErrorRate" />
          </el-form-item>
          <el-form-item label="严重级别">
            <el-select v-model="ruleForm.severity">
              <el-option label="严重" value="critical" />
              <el-option label="警告" value="warning" />
              <el-option label="提示" value="info" />
            </el-select>
          </el-form-item>
          <el-form-item label="监控维度">
            <el-select v-model="ruleForm.dimension" filterable allow-create>
              <el-option label="Kubernetes" value="kubernetes" />
              <el-option label="微服务" value="microservice" />
              <el-option label="中间件" value="middleware" />
              <el-option label="可用性" value="availability" />
            </el-select>
          </el-form-item>
          <el-form-item label="持续时间">
            <el-input v-model="ruleForm.for" placeholder="5m" />
          </el-form-item>
          <el-form-item :label="`${queryLanguage} 表达式`" class="full-width">
            <CodeEditorField
              v-model="ruleForm.expr"
              :language="ruleSource === 'victoria_metrics' ? 'metricsql' : 'text'"
              :completions="activeQueryCompletions"
              min-height="180px"
              max-height="360px"
              :placeholder="`输入 ${queryLanguage} 表达式`"
            />
            <div v-if="ruleSource === 'victoria_metrics'" class="editor-hint">
              <span>输入指标名会自动联想，也可以按 Ctrl+Space 手动唤起。</span>
              <span v-if="metricsQLCompletionsLoading">正在加载当前 VictoriaMetrics 指标...</span>
            </div>
            <div class="promql-check-row">
              <el-button :loading="testingPromQL" @click="testPromQL">测试 {{ queryLanguage }}</el-button>
              <span v-if="promqlResult" :class="promqlResult.success ? 'text-success' : 'text-danger'">{{ promqlResult.message }}</span>
            </div>
          </el-form-item>
          <el-form-item label="告警摘要" class="full-width">
            <el-input v-model="ruleForm.summary" placeholder="支持 {{ $labels.instance }} 等规则模板变量" />
          </el-form-item>
          <el-form-item label="定位说明" class="full-width">
            <el-input v-model="ruleForm.description" type="textarea" :rows="4" />
          </el-form-item>
          <el-form-item label="启用规则">
            <el-switch v-model="ruleForm.enabled" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="ruleDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveRule">确定</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="previewVisible" :title="`${sourceLabel}规则 YAML 预览`" size="65%">
      <pre class="yaml-preview">{{ previewYAML }}</pre>
    </el-drawer>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import CodeEditorField from '../../../components/CodeEditorField.vue'
import SectionCard from '../../../components/SectionCard.vue'

const loading = ref(false)
const saving = ref(false)
const previewing = ref(false)
const importingRules = ref(false)
const testingPromQL = ref(false)
const metricsQLCompletionsLoading = ref(false)
const promqlResult = ref(null)
const config = ref(null)
const ruleSource = ref('victoria_metrics')
const modeSelection = ref('form')
const expandedGroups = ref([])
const ruleDialogVisible = ref(false)
const previewVisible = ref(false)
const previewYAML = ref('')
const selectedTemplate = ref('')
const editingGroupIndex = ref(-1)
const editingRuleIndex = ref(-1)
const ruleForm = reactive(emptyRule())

const metricsQLFunctionNames = [
  'absent', 'absent_over_time', 'avg', 'avg_over_time', 'bottomk', 'changes', 'clamp_max', 'clamp_min',
  'count', 'count_over_time', 'delta', 'histogram_quantile', 'increase', 'irate', 'label_join',
  'label_replace', 'last_over_time', 'max', 'max_over_time', 'min', 'min_over_time', 'predict_linear',
  'quantile', 'rate', 'resets', 'scalar', 'sort', 'sort_desc', 'stddev', 'stdvar', 'sum', 'sum_over_time',
  'time', 'topk', 'vector'
]
const metricsQLKeywordNames = [
  'and', 'bool', 'by', 'group_left', 'group_right', 'ignoring', 'offset', 'on', 'or', 'unless', 'without'
]
const staticMetricsQLCompletions = [
  ...metricsQLFunctionNames.map((label) => ({ label, type: 'function', detail: 'MetricsQL 函数' })),
  ...metricsQLKeywordNames.map((label) => ({ label, type: 'keyword', detail: 'MetricsQL 关键字' }))
]
const metricsQLCompletions = ref(staticMetricsQLCompletions)
let metricsQLSuggestionsLoaded = false

const prometheusTemplateMap = {
  targetDown: { name: 'TargetDown', expr: 'up == 0', for: '3m', severity: 'critical', dimension: 'availability', summary: '采集目标 {{ $labels.instance }} 不可达', description: '采集任务 {{ $labels.job }} 的实例 {{ $labels.instance }} 已连续 3 分钟无法抓取指标。' },
  deploymentNoReady: { name: 'DeploymentNoReadyReplicas', expr: 'kube_deployment_spec_replicas > 0 and on(namespace, deployment) kube_deployment_status_replicas_available == 0', for: '5m', severity: 'critical', dimension: 'kubernetes', summary: 'Deployment {{ $labels.namespace }}/{{ $labels.deployment }} 无可用副本', description: '请检查 Pod 状态、事件、调度结果和容器日志。' },
  containerRestart: { name: 'ContainerRestartFrequently', expr: 'increase(kube_pod_container_status_restarts_total[30m]) >= 3', for: '5m', severity: 'warning', dimension: 'kubernetes', summary: '容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 频繁重启', description: '最近 30 分钟新增重启次数达到阈值，请结合终止原因、事件和日志定位。' },
  nodeCPU: { name: 'NodeCPUHigh', expr: '100 - avg by(instance) (rate(node_cpu_seconds_total{mode="idle"}[5m])) * 100 > 85', for: '10m', severity: 'warning', dimension: 'kubernetes', summary: '节点 {{ $labels.instance }} CPU 使用率过高', description: '节点 CPU 使用率持续超过 85%，请定位高负载进程和工作负载。' },
  nodeMemory: { name: 'NodeMemoryHigh', expr: '(1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) * 100 > 90', for: '10m', severity: 'warning', dimension: 'kubernetes', summary: '节点 {{ $labels.instance }} 内存使用率过高', description: '节点可用内存不足，请检查工作负载使用量、缓存和内存泄漏。' },
  nodeDisk: { name: 'NodeDiskHigh', expr: '(1 - node_filesystem_avail_bytes{fstype=~"ext4|xfs"} / node_filesystem_size_bytes{fstype=~"ext4|xfs"}) * 100 > 85', for: '10m', severity: 'warning', dimension: 'kubernetes', summary: '节点 {{ $labels.instance }} 磁盘 {{ $labels.mountpoint }} 使用率过高', description: '文件系统使用率持续超过 85%，请检查大文件、日志和临时数据。' },
  containerOOM: { name: 'ContainerOOMKilled', expr: '(kube_pod_container_status_last_terminated_reason{reason="OOMKilled"} == 1) and on(namespace,pod,container) (increase(kube_pod_container_status_restarts_total[15m]) > 0)', for: '1m', severity: 'critical', dimension: 'kubernetes', summary: '容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 发生 OOMKilled', description: '最近 15 分钟发生了新的 OOMKilled 重启，请检查内存限制、实际使用量和应用堆配置。' },
  http5xx: { name: 'ServiceHttp5xxHighErrorRate', expr: 'sum by(app) (rate(http_server_requests_seconds_count{status=~"5.."}[5m])) / clamp_min(sum by(app) (rate(http_server_requests_seconds_count[5m])), 0.001) * 100 > 5', for: '5m', severity: 'critical', dimension: 'microservice', summary: '服务 {{ $labels.app }} 的 HTTP 5xx 错误率过高', description: '最近 5 分钟 5xx 错误率持续超过 5%，请检查应用日志、依赖服务和数据库。' },
  jvmHeap: { name: 'ServiceJvmHeapHighUsage', expr: 'sum by(app, instance) (jvm_memory_used_bytes{area="heap"}) / clamp_min(sum by(app, instance) (jvm_memory_max_bytes{area="heap"}), 1) * 100 > 85', for: '10m', severity: 'warning', dimension: 'microservice', summary: '服务 {{ $labels.app }} JVM 堆内存使用率过高', description: 'JVM 堆内存持续超过 85%，请检查对象增长、GC 和堆配置。' },
  redisDown: { name: 'RedisDown', expr: 'redis_up == 0', for: '3m', severity: 'critical', dimension: 'middleware', summary: 'Redis 实例 {{ $labels.instance }} 不可用', description: 'Redis Exporter 无法连接实例，请检查进程、网络、认证和主从状态。' },
  rabbitDown: { name: 'RabbitMQDown', expr: 'up{job="rabbitmq"} == 0', for: '3m', severity: 'critical', dimension: 'middleware', summary: 'RabbitMQ 实例 {{ $labels.instance }} 不可达', description: '请检查 RabbitMQ 节点、管理端口和网络联通性。' },
  zookeeperDown: { name: 'ZooKeeperDown', expr: 'up{job="zookeeper"} == 0', for: '3m', severity: 'critical', dimension: 'middleware', summary: 'ZooKeeper 实例 {{ $labels.instance }} 不可达', description: '请检查 ZooKeeper 进程、端口和网络联通性。' },
  stormLeader: { name: 'StormNimbusLeaderDown', expr: 'storm_nimbus_leader == 0', for: '3m', severity: 'critical', dimension: 'middleware', summary: 'Storm Nimbus Leader 不可用', description: '集群没有活跃的 Nimbus Leader，请检查 Nimbus 进程和 ZooKeeper 连接。' }
}

const lokiTemplateMap = {
  errorBurst: { name: 'ApplicationErrorLogBurst', expr: 'sum by (namespace, app) (rate({namespace=~".+"} |~ "(?i)(error|exception|fatal)" [5m])) > 1', for: '5m', severity: 'warning', dimension: 'log', summary: '应用 {{ $labels.namespace }}/{{ $labels.app }} 错误日志持续增加', description: '最近 5 分钟错误、异常或致命日志增长较快，请结合日志上下文定位。' },
  oomLog: { name: 'ApplicationOOMLogDetected', expr: 'sum by (namespace, pod, container) (count_over_time({namespace=~".+"} |~ "(?i)(outofmemoryerror|oomkilled|cannot allocate memory)" [5m])) > 0', for: '1m', severity: 'critical', dimension: 'log', summary: '容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 出现内存不足日志', description: '日志中检测到内存不足特征，请检查容器限制、JVM 堆和节点内存。' },
  panicLog: { name: 'ApplicationPanicLogDetected', expr: 'sum by (namespace, pod, container) (count_over_time({namespace=~".+"} |~ "(?i)(panic:|segmentation fault|fatal error)" [5m])) > 0', for: '1m', severity: 'critical', dimension: 'log', summary: '容器 {{ $labels.namespace }}/{{ $labels.pod }}/{{ $labels.container }} 出现崩溃日志', description: '日志中检测到进程崩溃特征，请检查对应时间点的完整堆栈和 Pod 状态。' }
}

const prometheusRuleTemplates = [
  { label: 'Kubernetes', items: [
    { key: 'deploymentNoReady', label: 'Deployment 无可用副本' },
    { key: 'containerRestart', label: '容器短时间频繁重启' },
    { key: 'containerOOM', label: '容器新发生 OOMKilled' },
    { key: 'nodeCPU', label: '节点 CPU 使用率过高' },
    { key: 'nodeMemory', label: '节点内存使用率过高' },
    { key: 'nodeDisk', label: '节点磁盘使用率过高' }
  ] },
  { label: '微服务', items: [
    { key: 'http5xx', label: 'HTTP 5xx 错误率过高' },
    { key: 'jvmHeap', label: 'JVM 堆内存使用率过高' }
  ] },
  { label: '中间件与可用性', items: [
    { key: 'targetDown', label: '采集目标不可达' },
    { key: 'redisDown', label: 'Redis 不可用' },
    { key: 'rabbitDown', label: 'RabbitMQ 不可用' },
    { key: 'zookeeperDown', label: 'ZooKeeper 不可用' },
    { key: 'stormLeader', label: 'Storm Nimbus Leader 不可用' }
  ] }
]

const lokiRuleTemplates = [
  { label: '日志异常', items: [
    { key: 'errorBurst', label: '错误日志持续增加' },
    { key: 'oomLog', label: '内存不足日志' },
    { key: 'panicLog', label: '进程崩溃日志' }
  ] }
]

const currentRuleSpec = computed(() => config.value?.[ruleSource.value] || { rule_groups: [], raw_rules_yaml: '' })
const sourceLabel = computed(() => ruleSource.value === 'loki' ? 'Loki ' : 'VictoriaMetrics ')
const queryLanguage = computed(() => ruleSource.value === 'loki' ? 'LogQL' : 'MetricsQL')
const activeTemplateMap = computed(() => ruleSource.value === 'loki' ? lokiTemplateMap : prometheusTemplateMap)
const activeRuleTemplates = computed(() => ruleSource.value === 'loki' ? lokiRuleTemplates : prometheusRuleTemplates)
const activeQueryCompletions = computed(() => ruleSource.value === 'victoria_metrics' ? metricsQLCompletions.value : [])

const enabledRuleCount = computed(() => (currentRuleSpec.value.rule_groups || []).reduce((total, group) => {
  if (!group.enabled) return total
  return total + (group.rules || []).filter((rule) => rule.enabled).length
}, 0))

function emptyRule() {
  return { id: '', name: '', enabled: true, expr: '', for: '5m', severity: 'warning', dimension: 'service', summary: '', description: '', labels: {}, annotations: {} }
}

function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

async function loadData() {
  try {
    loading.value = true
    const payload = await apiGet('/api/web/monitoring')
    config.value = clone(payload.config)
    normalizeRuleCollections(config.value)
    modeSelection.value = currentRuleSpec.value.rules_mode || 'form'
    expandedGroups.value = currentRuleSpec.value.rule_groups.map((group) => group.id)
    void loadMetricsQLSuggestions()
  } catch (error) {
    ElMessage.error(error.message || '加载告警规则失败')
  } finally {
    loading.value = false
  }
}

async function loadMetricsQLSuggestions() {
  if (metricsQLSuggestionsLoaded || metricsQLCompletionsLoading.value) return
  try {
    metricsQLCompletionsLoading.value = true
    const payload = await apiGet('/api/web/monitoring/metricsql-suggestions', { source: 'victoria_metrics' })
    const dynamicOptions = [
      ...(payload.metrics || []).map((label) => ({ label, type: 'variable', detail: 'VictoriaMetrics 指标' })),
      ...(payload.labels || []).map((label) => ({ label, type: 'property', detail: '指标标签' }))
    ]
    const seen = new Set()
    metricsQLCompletions.value = [...dynamicOptions, ...staticMetricsQLCompletions].filter((item) => {
      const key = `${item.type}:${item.label}`
      if (seen.has(key)) return false
      seen.add(key)
      return true
    })
    metricsQLSuggestionsLoaded = true
  } catch {
    // 数据源暂时不可用时仍保留内置函数和关键字联想，不阻断规则编辑。
  } finally {
    metricsQLCompletionsLoading.value = false
  }
}

async function changeMode(nextMode) {
  if (!config.value) return


  if (nextMode === 'form' && currentRuleSpec.value.raw_rules_yaml?.trim()) {
    try {
      importingRules.value = true
      await parseCurrentRulesYAML()
    } catch (error) {
      modeSelection.value = 'yaml'
      currentRuleSpec.value.rules_mode = 'yaml'
      ElMessage.error(error.message || '解析规则 YAML 失败，已保留 YAML 模式')
      return
    } finally {
      importingRules.value = false
    }
  }

  if (nextMode === 'yaml' && !currentRuleSpec.value.raw_rules_yaml) {
    try {
      const payload = await apiPost('/api/web/monitoring/preview', config.value)
      currentRuleSpec.value.raw_rules_yaml = ruleSource.value === 'loki' ? (payload.bundle.loki_rules_yaml || '') : (payload.bundle.vmalert_rules_yaml || '')
    } catch (error) {
      modeSelection.value = 'form'
      ElMessage.error(error.message || '生成规则 YAML 失败')
      return
    }
  }
  currentRuleSpec.value.rules_mode = nextMode
}

function changeRuleSource() {
  selectedTemplate.value = ''
  promqlResult.value = null
  modeSelection.value = currentRuleSpec.value.rules_mode || 'form'
  expandedGroups.value = currentRuleSpec.value.rule_groups.map((group) => group.id)
}

function normalizeRuleCollections(nextConfig) {
  for (const source of ['victoria_metrics', 'loki']) {
    const spec = nextConfig?.[source]
    if (!spec) continue
    spec.rule_groups = (spec.rule_groups || []).map((group) => ({ ...group, rules: group.rules || [] }))
  }
}

async function saveConfig() {
  try {
    saving.value = true
    currentRuleSpec.value.rules_mode = modeSelection.value
	const payload = await apiPost('/api/web/monitoring/apply', {
	  config: config.value,
	  change_summary: `更新${sourceLabel.value}告警规则`
	})
    config.value = clone(payload.config)
    modeSelection.value = currentRuleSpec.value.rules_mode
	ElMessage.success(payload.message || '告警规则已保存并生效')
  } catch (error) {
    ElMessage.error(error.message || '保存告警规则失败')
  } finally {
    saving.value = false
  }
}

async function previewRules() {
  try {
    previewing.value = true
    currentRuleSpec.value.rules_mode = modeSelection.value
    const payload = await apiPost('/api/web/monitoring/preview', config.value)
	previewYAML.value = ruleSource.value === 'loki' ? (payload.bundle.loki_rules_yaml || '') : (payload.bundle.vmalert_rules_yaml || '')
    previewVisible.value = true
  } catch (error) {
    ElMessage.error(error.message || '预览告警规则失败')
  } finally {
    previewing.value = false
  }
}

async function addGroup() {
  try {
    const { value } = await ElMessageBox.prompt('请输入规则组名称', '新增规则组', {
      inputPattern: /^[a-zA-Z0-9_-]+$/, inputErrorMessage: '请使用字母、数字、下划线或中划线'
    })
    const group = { id: `group-${Date.now()}`, name: value.trim(), interval: '30s', enabled: true, rules: [] }
    currentRuleSpec.value.rule_groups.push(group)
    expandedGroups.value.push(group.id)
  } catch {
    // 用户取消新增。
  }
}

async function editGroup(group, index) {
  try {
    const { value } = await ElMessageBox.prompt('格式：规则组名称,计算间隔', '编辑规则组', {
      inputValue: `${group.name},${group.interval || '30s'}`
    })
    const [name, interval = '30s'] = value.split(',').map((item) => item.trim())
    if (!name) return
    currentRuleSpec.value.rule_groups[index] = { ...group, name, interval }
  } catch {
    // 用户取消编辑。
  }
}

async function removeGroup(index) {
  try {
    await ElMessageBox.confirm('删除规则组会同时删除组内全部规则，是否继续？', '删除确认', { type: 'warning' })
    currentRuleSpec.value.rule_groups.splice(index, 1)
  } catch {
    // 用户取消删除。
  }
}

function openRuleDialog(groupIndex, row = null, ruleIndex = -1) {
  editingGroupIndex.value = groupIndex
  editingRuleIndex.value = ruleIndex
  selectedTemplate.value = ''
  promqlResult.value = null
  Object.assign(ruleForm, emptyRule(), row ? clone(row) : {})
  ruleDialogVisible.value = true
  if (ruleSource.value === 'victoria_metrics') void loadMetricsQLSuggestions()
}

async function importRulesToForm() {
  try {
    await ElMessageBox.confirm('解析成功后会用 YAML 中的规则替换当前表单规则，是否继续？', '导入确认', { type: 'warning' })
    importingRules.value = true
    const payload = await parseCurrentRulesYAML()
    ElMessage.success(payload.message || '规则已解析到表单')
  } catch (error) {
    if (error !== 'cancel') ElMessage.error(error.message || '解析规则 YAML 失败')
  } finally {
    importingRules.value = false
  }
}

async function parseCurrentRulesYAML() {
  const yaml = currentRuleSpec.value.raw_rules_yaml?.trim()
  if (!yaml) throw new Error('规则 YAML 不能为空')

  const payload = await apiPost('/api/web/monitoring/import-rules', { yaml })
  currentRuleSpec.value.rule_groups = (payload.rule_groups || []).map((group) => ({ ...group, rules: group.rules || [] }))
  currentRuleSpec.value.rules_mode = 'form'
  modeSelection.value = 'form'
  expandedGroups.value = currentRuleSpec.value.rule_groups.map((group) => group.id)
  return payload
}

async function testPromQL() {
  if (!ruleForm.expr.trim()) {
	ElMessage.warning(`请先填写 ${queryLanguage.value} 表达式`)
    return
  }
  try {
    testingPromQL.value = true
    const source = ruleSource.value === 'victoria_metrics' ? 'victoria-metrics' : ruleSource.value
    promqlResult.value = await apiPost('/api/web/monitoring/test-promql', { expression: ruleForm.expr, source })
    ElMessage.success(promqlResult.value.message || `${queryLanguage.value} 可以正常执行`)
  } catch (error) {
	promqlResult.value = { success: false, message: error.message || `${queryLanguage.value} 测试失败` }
    ElMessage.error(promqlResult.value.message)
  } finally {
    testingPromQL.value = false
  }
}

function applyTemplate(key) {
  if (!key || !activeTemplateMap.value[key]) return
  Object.assign(ruleForm, emptyRule(), clone(activeTemplateMap.value[key]), { enabled: true })
}

function saveRule() {
  if (!ruleForm.name.trim() || !ruleForm.expr.trim()) {
    ElMessage.warning(`规则名称和 ${queryLanguage.value} 不能为空`)
    return
  }
  const item = clone(ruleForm)
  item.id = item.id || `rule-${Date.now()}`
  const group = currentRuleSpec.value.rule_groups[editingGroupIndex.value]
  group.rules = group.rules || []
  const rules = group.rules
  if (editingRuleIndex.value >= 0) rules.splice(editingRuleIndex.value, 1, item)
  else rules.push(item)
  ruleDialogVisible.value = false
}

async function removeRule(groupIndex, ruleIndex) {
  try {
    await ElMessageBox.confirm('确认删除这条告警规则吗？', '删除确认', { type: 'warning' })
    const group = currentRuleSpec.value.rule_groups[groupIndex]
    group.rules = group.rules || []
    group.rules.splice(ruleIndex, 1)
  } catch {
    // 用户取消删除。
  }
}

function severityType(value) {
  return { critical: 'danger', warning: 'warning', info: 'info' }[value] || 'info'
}

function severityText(value) {
  return { critical: '严重', warning: '警告', info: '提示' }[value] || value
}

onMounted(loadData)
</script>
