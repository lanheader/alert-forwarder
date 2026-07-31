<template>
  <div class="page-stack">
    <SectionCard title="采集任务" description="通过表单或 YAML 维护 vmagent 采集任务，保存后配置同步端会自动加载。">
      <template #extra>
        <div class="filter-row">
          <el-radio-group v-model="modeSelection" @change="changeMode">
            <el-radio-button value="form">表单模式</el-radio-button>
            <el-radio-button value="yaml">YAML 模式</el-radio-button>
          </el-radio-group>
          <el-button :loading="previewing" @click="previewConfig">预览结果</el-button>
          <el-button type="primary" :loading="saving" @click="saveConfig">保存并生效</el-button>
        </div>
      </template>

      <div v-if="loading || !config" class="console-loading">
        <el-skeleton :rows="10" animated />
      </div>

      <template v-else-if="modeSelection === 'form'">
        <el-form label-position="top">
          <div class="form-grid monitoring-form-grid monitoring-form-grid--three">
            <el-form-item label="默认采集间隔">
              <el-input v-model="config.victoria_metrics.scrape_interval" placeholder="15s" />
            </el-form-item>
            <el-form-item label="配置检查间隔">
              <el-input v-model="config.victoria_metrics.config_check_interval" placeholder="30s" />
            </el-form-item>
            <el-form-item label="指标保留时间">
              <el-input v-model="config.victoria_metrics.retention" placeholder="15d" />
            </el-form-item>
          </div>
        </el-form>

        <div class="table-toolbar">
          <div>
            <strong>Job 列表</strong>
            <span>支持静态地址、Kubernetes Endpoints 和 Pod 自动发现。</span>
          </div>
          <el-button type="primary" @click="openJobDialog()">新增 Job</el-button>
        </div>

        <el-table :data="config.victoria_metrics.jobs" border>
          <el-table-column prop="name" label="Job 名称" min-width="190" />
          <el-table-column label="类型" width="180">
            <template #default="{ row }">{{ jobTypeLabel(row.type) }}</template>
          </el-table-column>
          <el-table-column prop="metrics_path" label="指标路径" width="150" />
          <el-table-column prop="interval" label="采集间隔" width="110" />
          <el-table-column label="目标范围" min-width="260" show-overflow-tooltip>
            <template #default="{ row }">{{ targetSummary(row) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="{ row }">
              <el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="140" fixed="right">
            <template #default="{ row, $index }">
              <el-button link type="primary" @click="openJobDialog(row, $index)">编辑</el-button>
              <el-button link type="danger" @click="removeJob($index)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </template>

      <template v-else>
        <el-alert title="YAML 模式会直接作为 vmagent.yml 发布；切回表单模式后，原有表单数据仍会保留。" type="info" show-icon :closable="false" />
        <CodeEditorField
          v-model="config.victoria_metrics.raw_config_yaml"
          class="yaml-editor section-gap"
          language="yaml"
          min-height="560px"
          max-height="780px"
          placeholder="直接编辑 vmagent.yml"
        />
      </template>
    </SectionCard>

    <el-dialog v-model="dialogVisible" :title="editingIndex >= 0 ? '编辑采集任务' : '新增采集任务'" width="760px" destroy-on-close>
      <el-form label-position="top">
        <div class="form-grid monitoring-form-grid">
          <el-form-item label="Job 名称">
            <el-input v-model="jobForm.name" placeholder="spring-boot-microservices" />
          </el-form-item>
          <el-form-item label="采集类型">
            <el-select v-model="jobForm.type">
              <el-option label="静态目标" value="static" />
              <el-option label="Kubernetes Endpoints" value="kubernetes_endpoints" />
              <el-option label="Kubernetes Pods" value="kubernetes_pods" />
            </el-select>
          </el-form-item>
          <el-form-item label="协议">
            <el-select v-model="jobForm.scheme">
              <el-option label="HTTP" value="http" />
              <el-option label="HTTPS" value="https" />
            </el-select>
          </el-form-item>
          <el-form-item label="指标路径">
            <el-input v-model="jobForm.metrics_path" placeholder="/metrics" />
          </el-form-item>
          <el-form-item label="采集间隔">
            <el-input v-model="jobForm.interval" placeholder="30s" />
          </el-form-item>
          <el-form-item label="超时时间">
            <el-input v-model="jobForm.timeout" placeholder="10s" />
          </el-form-item>
          <el-form-item v-if="jobForm.type === 'static'" label="静态目标" class="full-width">
            <el-input v-model="jobForm.targetsText" type="textarea" :rows="5" placeholder="每行一个 host:port" />
          </el-form-item>
          <template v-else>
            <el-form-item label="命名空间" class="full-width">
              <el-select v-model="jobForm.namespaces" multiple filterable allow-create default-first-option placeholder="留空表示全部命名空间">
                <el-option v-for="item in namespaceOptions" :key="item" :label="item" :value="item" />
              </el-select>
            </el-form-item>
            <el-form-item label="应用标签 Key">
              <el-input v-model="jobForm.app_label" placeholder="app" />
            </el-form-item>
            <el-form-item label="应用匹配表达式（正则）">
              <el-input v-model="jobForm.app_pattern" placeholder="^jt-.*" />
              <div class="help-text">按应用标签过滤。项目开头变化时只需要修改这里，例如 <code>^jt-.*</code>。</div>
            </el-form-item>
            <el-form-item label="端口号">
              <el-input-number v-model="jobForm.port_number" :min="1" :max="65535" controls-position="right" placeholder="8080" />
            </el-form-item>
            <el-form-item label="端口名称（可选）">
              <el-input v-model="jobForm.port_name" placeholder="留空时只按端口号过滤" />
            </el-form-item>
          </template>
          <el-form-item label="启用任务">
            <el-switch v-model="jobForm.enabled" />
          </el-form-item>
          <el-form-item label="保留目标标签">
            <el-switch v-model="jobForm.honor_labels" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveJob">确定</el-button>
      </template>
    </el-dialog>

    <el-drawer v-model="previewVisible" title="vmagent.yml 预览" size="65%">
      <pre class="yaml-preview">{{ previewYAML }}</pre>
    </el-drawer>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import CodeEditorField from '../../../components/CodeEditorField.vue'
import SectionCard from '../../../components/SectionCard.vue'

const loading = ref(false)
const saving = ref(false)
const previewing = ref(false)
const config = ref(null)
const modeSelection = ref('form')
const namespaceOptions = ref([])
const dialogVisible = ref(false)
const previewVisible = ref(false)
const previewYAML = ref('')
const editingIndex = ref(-1)
const jobForm = reactive(emptyJob())

function emptyJob() {
  return {
    id: '', name: '', enabled: true, type: 'static', scheme: 'http', metrics_path: '/metrics',
    interval: '30s', timeout: '10s', targetsText: '', namespaces: [], app_label: 'app',
    app_pattern: '', port_name: '', port_number: null, honor_labels: false, extra_labels: {}
  }
}

function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

function normalizeOptionValues(options) {
  return (options || [])
    .map((item) => {
      if (typeof item === 'string') {
        return item.trim()
      }
      if (item && typeof item === 'object') {
        return String(item.Value || '').trim()
      }
      return ''
    })
    .filter(Boolean)
}

function splitLines(value) {
  return String(value || '').split(/[\n,;]+/).map((item) => item.trim()).filter(Boolean)
}

async function loadData() {
  try {
    loading.value = true
    const [payload, settings] = await Promise.all([apiGet('/api/web/monitoring'), apiGet('/api/web/settings')])
    config.value = clone(payload.config)
    modeSelection.value = config.value.victoria_metrics.config_mode || 'form'
    namespaceOptions.value = normalizeOptionValues(settings.NamespaceOptions)
  } catch (error) {
    ElMessage.error(error.message || '加载采集任务失败')
  } finally {
    loading.value = false
  }
}

async function changeMode(nextMode) {
  if (!config.value) return
  if (nextMode === 'yaml' && !config.value.victoria_metrics.raw_config_yaml) {
    try {
      const payload = await apiPost('/api/web/monitoring/preview', config.value)
      config.value.victoria_metrics.raw_config_yaml = payload.bundle.vmagent_yaml || ''
    } catch (error) {
      modeSelection.value = 'form'
      ElMessage.error(error.message || '生成 YAML 失败')
      return
    }
  }
  config.value.victoria_metrics.config_mode = nextMode
}

async function saveConfig() {
  try {
    saving.value = true
    config.value.victoria_metrics.config_mode = modeSelection.value
	const payload = await apiPost('/api/web/monitoring/apply', {
	  config: config.value,
	  change_summary: '更新 vmagent 采集任务'
	})
    config.value = clone(payload.config)
    modeSelection.value = config.value.victoria_metrics.config_mode
	ElMessage.success(payload.message || '采集任务已保存并生效')
  } catch (error) {
    ElMessage.error(error.message || '保存采集任务失败')
  } finally {
    saving.value = false
  }
}

async function previewConfig() {
  try {
    previewing.value = true
    config.value.victoria_metrics.config_mode = modeSelection.value
    const payload = await apiPost('/api/web/monitoring/preview', config.value)
    previewYAML.value = payload.bundle.vmagent_yaml || ''
    previewVisible.value = true
  } catch (error) {
    ElMessage.error(error.message || '预览配置失败')
  } finally {
    previewing.value = false
  }
}

function openJobDialog(row, index = -1) {
  editingIndex.value = index
  const value = row ? clone(row) : emptyJob()
  Object.assign(jobForm, emptyJob(), value, {
    targetsText: (value.static_targets || []).join('\n'),
    namespaces: value.namespaces || [],
    port_number: value.port_number || null
  })
  dialogVisible.value = true
}

function saveJob() {
  if (!jobForm.name.trim()) {
    ElMessage.warning('请输入 Job 名称')
    return
  }
  const item = clone(jobForm)
  item.id = item.id || `job-${Date.now()}`
  item.static_targets = splitLines(item.targetsText)
  item.namespaces = item.namespaces || []
  item.port_number = Number(item.port_number || 0)
  delete item.targetsText
  if (editingIndex.value >= 0) config.value.victoria_metrics.jobs.splice(editingIndex.value, 1, item)
  else config.value.victoria_metrics.jobs.push(item)
  dialogVisible.value = false
}

async function removeJob(index) {
  try {
    await ElMessageBox.confirm('确认删除这个采集任务吗？', '删除确认', { type: 'warning' })
    config.value.victoria_metrics.jobs.splice(index, 1)
  } catch {
    // 用户取消删除。
  }
}

function jobTypeLabel(value) {
  return { static: '静态目标', kubernetes_endpoints: 'Kubernetes Endpoints', kubernetes_pods: 'Kubernetes Pods' }[value] || value
}

function targetSummary(row) {
  if (row.type === 'static') return (row.static_targets || []).join('、') || '-'
  const namespaces = (row.namespaces || []).join('、') || '全部命名空间'
  const port = row.port_number ? ` / 端口=${row.port_number}` : row.port_name ? ` / 端口名=${row.port_name}` : ''
  return `${namespaces} / ${row.app_label || 'app'}=${row.app_pattern || '全部'}${port}`
}

onMounted(loadData)
</script>
