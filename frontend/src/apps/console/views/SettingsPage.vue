<template>
  <div class="page-stack">
    <SectionCard title="基础设置" description="保存后立即生效；这里维护基础数据源和告警过滤配置。">
      <div v-if="loading && !ready" class="console-loading">
        <el-skeleton :rows="12" animated />
      </div>

      <template v-else>
        <el-tabs v-model="activeTab" @tab-change="handleTabChange">
          <el-tab-pane label="基础信息" name="general">
            <div class="form-section">
              <div class="form-grid">
                <el-form-item label="集群名称">
                  <el-input v-model="form.clusterName" placeholder="例如：极兔 UAT 集群" />
                </el-form-item>
                <el-form-item label="默认命名空间">
                  <el-select v-model="form.defaultNamespace" placeholder="请选择命名空间" clearable filterable>
                    <el-option v-for="item in namespaceOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
                  </el-select>
                </el-form-item>
                <el-form-item label="默认统计窗口（小时）">
                  <el-input-number v-model="form.defaultWindowHours" :min="1" :step="24" style="width: 100%;" />
                </el-form-item>
                <el-form-item label="微服务 Job">
                  <el-input v-model="form.microserviceJob" placeholder="例如：spring-boot-microservices" />
                </el-form-item>
                <el-form-item label="中间件应用列表" class="full-width">
                  <el-input
                    v-model="form.middlewareAppsText"
                    type="textarea"
                    :rows="5"
                    placeholder="每行一个应用，或使用逗号分隔"
                  />
                  <div class="help-text">例如：rabbitmq、zookeeper、zkui、xxl-job、apollo-configservice。</div>
                </el-form-item>
              </div>
            </div>
          </el-tab-pane>

		  <el-tab-pane label="VictoriaMetrics" name="prometheus">
            <EndpointForm v-model="form.prometheus" />
            <div class="inline-form__actions">
			  <el-button :loading="testing.prometheus" @click="testConnection('prometheus')">测试 VictoriaMetrics 连接</el-button>
            </div>
          </el-tab-pane>

          <el-tab-pane label="Loki" name="loki">
            <EndpointForm v-model="form.loki" />
            <div class="inline-form__actions">
              <el-button :loading="testing.loki" @click="testConnection('loki')">测试 Loki 连接</el-button>
            </div>
          </el-tab-pane>

          <el-tab-pane label="Kubernetes" name="kubernetes">
            <EndpointForm v-model="form.kubernetes" />
            <div class="inline-form__actions">
              <el-button :loading="testing.kubernetes" @click="testConnection('kubernetes')">测试 Kubernetes 连接</el-button>
            </div>
          </el-tab-pane>

          <el-tab-pane label="告警过滤" name="filters">
            <div class="form-grid">
              <el-form-item label="启用命名空间过滤" class="full-width">
                <el-switch v-model="form.alertFilterEnabled" active-text="已启用" inactive-text="已关闭" />
                <div class="help-text">关闭后，不会按命名空间排除告警。</div>
              </el-form-item>
              <el-form-item label="排除命名空间" class="full-width">
                <el-input
                  v-model="form.alertFilterNamespacesText"
                  type="textarea"
                  :rows="5"
                  placeholder="每行一个命名空间，或使用逗号分隔"
                />
                <div class="help-text">这些命名空间命中的告警，在启用过滤时不会继续发送。</div>
              </el-form-item>
            </div>
          </el-tab-pane>

        </el-tabs>

        <div class="inline-form__actions">
          <el-button type="primary" :loading="saving" @click="saveSettings">保存基础设置</el-button>
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import EndpointForm from '../../../components/EndpointSettingsForm.vue'

const route = useRoute()
const router = useRouter()
const activeTab = ref('general')
const loading = ref(false)
const saving = ref(false)
const ready = ref(false)
const namespaceOptions = ref([])
const testing = reactive({
  prometheus: false,
  loki: false,
  kubernetes: false
})

const form = reactive({
  clusterName: '',
  defaultNamespace: '',
  defaultWindowHours: 168,
  microserviceJob: '',
  middlewareAppsText: '',
  alertFilterEnabled: false,
  alertFilterNamespacesText: '',
  prometheus: {
    url: '',
    timeout: '5s',
    bearerToken: '',
    insecureSkipVerify: false,
    caFile: ''
  },
  loki: {
    url: '',
    timeout: '5s',
    bearerToken: '',
    insecureSkipVerify: false,
    caFile: ''
  },
  kubernetes: {
    url: '',
    timeout: '5s',
    bearerToken: '',
    insecureSkipVerify: false,
    caFile: ''
  }
})

const validTabs = new Set(['general', 'prometheus', 'loki', 'kubernetes', 'filters'])

function splitLines(value) {
  return String(value || '')
    .split(/[\n,;]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

function mapEndpoint(prefix, payload) {
  form[prefix] = {
    url: payload?.URL || '',
    timeout: payload?.Timeout || '5s',
    bearerToken: payload?.BearerToken || '',
    insecureSkipVerify: Boolean(payload?.InsecureSkipVerify),
    caFile: payload?.CAFile || ''
  }
}

function buildPayload() {
  return {
    cluster_name: form.clusterName,
    default_namespace: form.defaultNamespace,
    default_window_hours: form.defaultWindowHours,
    microservice_job: form.microserviceJob,
    middleware_apps: splitLines(form.middlewareAppsText),
    alert_filter_enabled: form.alertFilterEnabled,
    alert_filter_namespaces: splitLines(form.alertFilterNamespacesText),
    prometheus: {
      url: form.prometheus.url,
      timeout: form.prometheus.timeout,
      bearer_token: form.prometheus.bearerToken,
      insecure_skip_verify: form.prometheus.insecureSkipVerify,
      ca_file: form.prometheus.caFile
    },
    loki: {
      url: form.loki.url,
      timeout: form.loki.timeout,
      bearer_token: form.loki.bearerToken,
      insecure_skip_verify: form.loki.insecureSkipVerify,
      ca_file: form.loki.caFile
    },
    kubernetes: {
      url: form.kubernetes.url,
      timeout: form.kubernetes.timeout,
      bearer_token: form.kubernetes.bearerToken,
      insecure_skip_verify: form.kubernetes.insecureSkipVerify,
      ca_file: form.kubernetes.caFile
    }
  }
}

function syncTabFromRoute() {
  const tab = String(route.query.tab || '').trim()
  activeTab.value = validTabs.has(tab) ? tab : 'general'
}

async function loadSettingsData() {
  const payload = await apiGet('/api/web/settings')
  form.clusterName = payload.ClusterName || ''
  form.defaultNamespace = payload.DefaultNamespace || ''
  form.defaultWindowHours = payload.DefaultWindowHours || 168
  form.microserviceJob = payload.MicroserviceJob || ''
  form.middlewareAppsText = payload.MiddlewareApps || ''
  form.alertFilterEnabled = Boolean(payload.AlertFilterEnabled)
  form.alertFilterNamespacesText = payload.AlertFilterNamespaces || ''
  mapEndpoint('prometheus', {
    URL: payload.PrometheusURL,
    Timeout: payload.PrometheusTimeout,
    BearerToken: payload.PrometheusBearerToken,
    InsecureSkipVerify: payload.PrometheusSkipTLSVerify,
    CAFile: payload.PrometheusCAFile
  })
  mapEndpoint('loki', {
    URL: payload.LokiURL,
    Timeout: payload.LokiTimeout,
    BearerToken: payload.LokiBearerToken,
    InsecureSkipVerify: payload.LokiSkipTLSVerify,
    CAFile: payload.LokiCAFile
  })
  mapEndpoint('kubernetes', {
    URL: payload.KubernetesURL,
    Timeout: payload.KubernetesTimeout,
    BearerToken: payload.KubernetesBearerToken,
    InsecureSkipVerify: payload.KubernetesSkipTLSVerify,
    CAFile: payload.KubernetesCAFile
  })
  namespaceOptions.value = payload.NamespaceOptions || []
}

async function loadData() {
  try {
    loading.value = true
    await loadSettingsData()
    ready.value = true
  } catch (error) {
    ElMessage.error(error.message || '加载基础设置失败')
  } finally {
    loading.value = false
  }
}

async function saveSettings() {
  try {
    saving.value = true
    const payload = await apiPost('/api/web/settings', buildPayload())
    ElMessage.success(payload.message || '基础设置已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存基础设置失败')
  } finally {
    saving.value = false
  }
}

async function testConnection(target) {
  try {
    testing[target] = true
    const payload = await apiPost('/api/web/settings/test-connection', {
      target,
      settings: buildPayload()
    })
    ElMessage.success(payload.message || '连接测试成功')
  } catch (error) {
    ElMessage.error(error.message || '连接测试失败')
  } finally {
    testing[target] = false
  }
}

function handleTabChange(name) {
  const tab = String(name || 'general')
  if (!validTabs.has(tab)) {
    return
  }

  const nextQuery = { ...route.query }
  if (tab === 'general') {
    delete nextQuery.tab
  } else {
    nextQuery.tab = tab
  }
  router.replace({ query: nextQuery })
}

watch(
  () => route.query.tab,
  () => {
    syncTabFromRoute()
  },
  { immediate: true }
)

onMounted(loadData)
</script>
