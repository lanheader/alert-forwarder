import { computed, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import {
  buildLegacyCommonEnvironment,
  clone,
  normalizeCommonEnvironmentDraft,
  normalizeKey,
  sanitizeCommonEnvironmentDrafts
} from '../lib/stackCatalog'

// useCommonEnvironment 收口多环境公共参数（命名空间、镜像仓库、数据库等）的
// 草稿同步、增删切换与提交序列化。commonConfig 是与主组件共享的响应式对象，
// 解构返回后，template 以及数据加载、安装/卸载等其它簇仍读写同一引用。
export function useCommonEnvironment() {
  const lastSelectedCommonEnvironment = ref('')
  const commonConfig = reactive({
    selectedEnvironment: '',
    environments: [],
    environmentName: '',
    namespace: '',
    controlPlaneURL: '',
    imageRegistry: '',
    imagePullSecret: '',
    storageClass: '',
    serviceType: 'ClusterIP',
    dbHost: '',
    dbPort: '3306',
    dbUser: 'root',
    dbPassword: '',
    nacosDBName: 'nacos',
    xxlJobDBName: 'xxl_job',
    apolloConfigDBName: 'apolloconfigdb',
    apolloPortalDBName: 'apolloportaldb'
  })

  const commonEnvironmentOptions = computed(() => commonConfig.environments.map((item, index) => ({
    key: item.key,
    label: item.key === commonConfig.selectedEnvironment
      ? (commonConfig.environmentName || item.name || `环境 ${index + 1}`)
      : (item.name || `环境 ${index + 1}`)
  })))

  function syncSelectedCommonEnvironmentDraft(key = lastSelectedCommonEnvironment.value || commonConfig.selectedEnvironment) {
    if (!key) {
      return
    }
    const index = commonConfig.environments.findIndex((item) => item.key === key)
    if (index < 0) {
      return
    }
    commonConfig.environments.splice(index, 1, normalizeCommonEnvironmentDraft({
      ...commonConfig.environments[index],
      name: commonConfig.environmentName,
      namespace: commonConfig.namespace,
      controlPlaneURL: commonConfig.controlPlaneURL,
      imageRegistry: commonConfig.imageRegistry,
      imagePullSecret: commonConfig.imagePullSecret,
      storageClass: commonConfig.storageClass,
      serviceType: commonConfig.serviceType,
      dbHost: commonConfig.dbHost,
      dbPort: commonConfig.dbPort,
      dbUser: commonConfig.dbUser,
      dbPassword: commonConfig.dbPassword,
      nacosDBName: commonConfig.nacosDBName,
      xxlJobDBName: commonConfig.xxlJobDBName,
      apolloConfigDBName: commonConfig.apolloConfigDBName,
      apolloPortalDBName: commonConfig.apolloPortalDBName
    }))
  }

  function loadSelectedCommonEnvironmentDraft(key = commonConfig.selectedEnvironment) {
    if (!commonConfig.environments.length) {
      return
    }
    const environment = commonConfig.environments.find((item) => item.key === key) || commonConfig.environments[0]
    commonConfig.selectedEnvironment = environment.key
    lastSelectedCommonEnvironment.value = environment.key
    Object.assign(commonConfig, {
      environmentName: environment.name,
      namespace: environment.namespace,
      controlPlaneURL: environment.controlPlaneURL,
      imageRegistry: environment.imageRegistry,
      imagePullSecret: environment.imagePullSecret,
      storageClass: environment.storageClass,
      serviceType: environment.serviceType || 'ClusterIP',
      dbHost: environment.dbHost,
      dbPort: environment.dbPort || '3306',
      dbUser: environment.dbUser || 'root',
      dbPassword: environment.dbPassword,
      nacosDBName: environment.nacosDBName || 'nacos',
      xxlJobDBName: environment.xxlJobDBName || 'xxl_job',
      apolloConfigDBName: environment.apolloConfigDBName || 'apolloconfigdb',
      apolloPortalDBName: environment.apolloPortalDBName || 'apolloportaldb'
    })
  }

  function buildEnvironmentDraft(name = '') {
    return normalizeCommonEnvironmentDraft({
      key: normalizeKey(name) || `environment-${Date.now()}`,
      name: name || `环境 ${commonConfig.environments.length + 1}`,
      serviceType: 'ClusterIP'
    }, {
      dbPort: '3306',
      dbUser: 'root',
      nacosDBName: 'nacos',
      xxlJobDBName: 'xxl_job',
      apolloConfigDBName: 'apolloconfigdb',
      apolloPortalDBName: 'apolloportaldb'
    })
  }

  function handleCommonEnvironmentChange(nextKey) {
    syncSelectedCommonEnvironmentDraft(lastSelectedCommonEnvironment.value)
    loadSelectedCommonEnvironmentDraft(nextKey)
  }

  function addCommonEnvironment() {
    syncSelectedCommonEnvironmentDraft()
    const current = commonConfig.environments.find((item) => item.key === commonConfig.selectedEnvironment)
    const draft = normalizeCommonEnvironmentDraft({
      ...(current || buildEnvironmentDraft()),
      key: '',
      name: `环境 ${commonConfig.environments.length + 1}`
    })
    commonConfig.environments = sanitizeCommonEnvironmentDrafts([...commonConfig.environments, draft])
    const next = commonConfig.environments[commonConfig.environments.length - 1]
    loadSelectedCommonEnvironmentDraft(next.key)
  }

  function removeCommonEnvironment() {
    if (commonConfig.environments.length <= 1) {
      ElMessage.warning('至少保留一套环境配置')
      return
    }
    syncSelectedCommonEnvironmentDraft()
    const index = commonConfig.environments.findIndex((item) => item.key === commonConfig.selectedEnvironment)
    if (index < 0) {
      return
    }
    commonConfig.environments.splice(index, 1)
    const fallback = commonConfig.environments[Math.max(0, index - 1)] || commonConfig.environments[0]
    loadSelectedCommonEnvironmentDraft(fallback.key)
  }

  function resolveConfiguredCommonEnvironment(common = {}, key = '') {
    const environments = Array.isArray(common?.environments) && common.environments.length
      ? common.environments
      : [buildLegacyCommonEnvironment({ stack: { common, namespace: common?.default_namespace || '' } })]
    const selectedKey = key || common?.selected_environment
    return environments.find((item) => String(item.key || '').trim() === String(selectedKey || '').trim())
      || environments[0]
      || null
  }

  function buildCommonConfigPayload() {
    syncSelectedCommonEnvironmentDraft()
    const environments = sanitizeCommonEnvironmentDrafts(commonConfig.environments)
    const selectedEnvironment = environments.find((item) => item.key === commonConfig.selectedEnvironment)?.key || environments[0]?.key || ''
    const active = environments.find((item) => item.key === selectedEnvironment) || environments[0] || buildEnvironmentDraft('默认环境')
    commonConfig.environments = environments
    commonConfig.selectedEnvironment = selectedEnvironment
    lastSelectedCommonEnvironment.value = selectedEnvironment
    return {
      selected_environment: selectedEnvironment,
      environments: environments.map((item) => ({
        key: item.key,
        name: item.name,
        namespace: item.namespace,
        control_plane_url: item.controlPlaneURL,
        image_registry: item.imageRegistry,
        image_pull_secret: item.imagePullSecret,
        storage_class: item.storageClass,
        service_type: item.serviceType,
        database: {
          host: item.dbHost,
          port: item.dbPort,
          user: item.dbUser,
          password: item.dbPassword,
          nacos_db_name: item.nacosDBName,
          xxljob_db_name: item.xxlJobDBName,
          apollo_config_db_name: item.apolloConfigDBName,
          apollo_portal_db_name: item.apolloPortalDBName
        }
      })),
      default_namespace: active.namespace,
      database: {
        host: active.dbHost,
        port: active.dbPort,
        user: active.dbUser,
        password: active.dbPassword,
        nacos_db_name: active.nacosDBName,
        xxljob_db_name: active.xxlJobDBName,
        apollo_config_db_name: active.apolloConfigDBName,
        apollo_portal_db_name: active.apolloPortalDBName
      }
    }
  }

  function applyCommonConfigToPayload(target) {
    const payload = buildCommonConfigPayload()
    target.stack.common = payload
    const active = resolveConfiguredCommonEnvironment(payload, payload.selected_environment)
    if (active) {
      target.stack.control_plane_url = active.control_plane_url || ''
      target.stack.image_registry = active.image_registry || ''
      target.stack.image_pull_secret = active.image_pull_secret || ''
      target.stack.storage_class = active.storage_class || ''
      target.stack.service_type = active.service_type || 'ClusterIP'
    }
    return payload
  }

  function applyCommonEnvironmentToPayload(target, environmentKey) {
    const environment = resolveConfiguredCommonEnvironment(target?.stack?.common, environmentKey)
    if (!environment) {
      return null
    }
    target.stack.common.selected_environment = environment.key
    target.stack.common.default_namespace = environment.namespace || ''
    target.stack.common.database = clone(environment.database || {})
    return environment
  }

  return {
    commonConfig,
    lastSelectedCommonEnvironment,
    commonEnvironmentOptions,
    syncSelectedCommonEnvironmentDraft,
    loadSelectedCommonEnvironmentDraft,
    handleCommonEnvironmentChange,
    addCommonEnvironment,
    removeCommonEnvironment,
    resolveConfiguredCommonEnvironment,
    buildCommonConfigPayload,
    applyCommonConfigToPayload,
    applyCommonEnvironmentToPayload
  }
}
