import { computed, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiPost } from '../../../api/client'
import { clone } from '../lib/stackCatalog'

// useInstallActions 收口监控套件与应用目录的安装/卸载动作：安装对话框状态、
// 目标环境选择、按监控分组或单项采集执行、应用安装/卸载确认，以及依赖启用与
// 键收集。busy 标志（bulkInstalling/operatingGroupKey/operatingKey/installSubmitting）
// 暴露给主组件的 busy 聚合 computed。直接调用 /install、/uninstall 部署接口。
export function useInstallActions({
  form,
  monitoringItems,
  commonConfig,
  syncSelectedCommonEnvironmentDraft,
  applyCommonConfigToPayload,
  applyCommonEnvironmentToPayload,
  resolveApplicationSpec,
  compactApplicationSpec,
  countEnabledApplications,
  loadData
}) {
  const installDialogVisible = ref(false)
  const installSubmitting = ref(false)
  const bulkInstalling = ref(false)
  const operatingKey = ref('')
  const operatingGroupKey = ref('')
  const installTarget = reactive({
    item: null,
    items: [],
    label: '',
    mode: 'install',
    subject: 'application',
    busyKey: '',
    isApplication: true,
    environment: ''
  })

  const installEnvironmentSummary = computed(() => {
    const environment = commonConfig.environments.find((item) => item.key === installTarget.environment)
    if (!environment) {
      return null
    }
    const details = []
    if (environment.serviceType) {
      details.push(`Service 类型：${environment.serviceType}`)
    }
    if (environment.dbHost) {
      details.push(`数据库：${environment.dbHost}${environment.dbPort ? `:${environment.dbPort}` : ''}`)
    }
    return {
      namespace: environment.namespace || '',
      description: details.join('；') || '安装时会自动套用该环境的公共参数。'
    }
  })

  const installDialogTitle = computed(() => installTarget.mode === 'uninstall' ? '选择卸载环境' : '选择部署环境')
  const installDialogConfirmText = computed(() => installTarget.mode === 'uninstall' ? '确认卸载' : '确认安装/更新')
  const installDialogHelpText = computed(() => {
    if (installTarget.mode === 'uninstall') {
      return '同一套模板可能部署在多个环境。这里选择本次要卸载的目标环境，只会删除该环境下选中的资源。'
    }
    if (installTarget.subject === 'monitoring') {
      return '监控套件模板可以复用到不同环境。这里选择本次安装或更新的目标环境，命名空间和公共参数会自动取该环境配置。'
    }
    return '同一套应用目录可以复用到不同环境。这里选择本次安装或更新的目标环境，命名空间和公共数据库参数会自动取该环境配置。'
  })

  function enableMonitoringModule(config, item) {
    item.dependencies.forEach((dependencyKey) => {
      const dependency = monitoringItems.find((candidate) => candidate.key === dependencyKey)
      if (dependency) {
        enableMonitoringModule(config, dependency)
      }
    })
    config.stack.modules[item.key] = true
  }

  function enabledDeploymentCount(config) {
    return monitoringItems.filter((item) => config?.stack?.modules?.[item.key]).length + countEnabledApplications(config)
  }

  function collectMonitoringModuleKeys(items) {
    const selected = new Set()
    const visit = (key) => {
      const normalizedKey = String(key || '').trim()
      if (!normalizedKey || selected.has(normalizedKey)) {
        return
      }
      const dependency = monitoringItems.find((candidate) => candidate.key === normalizedKey)
      ;(dependency?.dependencies || []).forEach(visit)
      selected.add(normalizedKey)
    }
    ;(items || []).forEach((item) => visit(item?.key))
    return Array.from(selected)
  }

  function collectApplicationInstallKeys(key, config = form.value, seen = new Set()) {
    const normalizedKey = String(key || '').trim()
    if (!normalizedKey || seen.has(normalizedKey)) {
      return Array.from(seen)
    }
    const spec = resolveApplicationSpec(normalizedKey, config)
    if (!spec) {
      return Array.from(seen)
    }
    ;(spec.dependencies || []).forEach((dependencyKey) => collectApplicationInstallKeys(dependencyKey, config, seen))
    seen.add(normalizedKey)
    return Array.from(seen)
  }

  function openMonitoringActionDialog(items, label, busyKey, mode) {
    syncSelectedCommonEnvironmentDraft()
    installTarget.item = null
    installTarget.items = items || []
    installTarget.label = label || '监控组件'
    installTarget.mode = mode
    installTarget.subject = 'monitoring'
    installTarget.busyKey = busyKey || ''
    installTarget.isApplication = false
    installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
    installDialogVisible.value = true
  }

  function openInstallAllMonitoringDialog() {
    openMonitoringActionDialog(monitoringItems, '监控套件', 'all', 'install')
  }

  function installMonitoringGroup(group) {
    openMonitoringActionDialog(group.items, group.label, group.key, 'install')
  }

  async function installMonitoringItem(item) {
    openMonitoringActionDialog([item], item.label, item.key, 'install')
  }

  async function executeMonitoringCollection(items, label, busyKey, environmentKey, mode) {
    const action = mode === 'uninstall' ? '卸载' : '安装/更新'
    let succeeded = false
    try {
      if (busyKey === 'all') {
        bulkInstalling.value = mode !== 'uninstall'
      } else {
        operatingGroupKey.value = busyKey
      }
      const next = clone(form.value)
      applyCommonConfigToPayload(next)
      const environment = applyCommonEnvironmentToPayload(next, environmentKey)
      if (!environment) {
        ElMessage.warning('请先选择可用的部署环境')
        return
      }
      next.stack.namespace = environment.namespace || next.stack.namespace
      if (mode !== 'uninstall' && !enabledDeploymentCount(next)) {
        Object.keys(next.stack.modules).forEach((key) => {
          next.stack.modules[key] = false
        })
      }
      if (mode === 'uninstall') {
        const payload = await apiPost('/api/web/monitoring/uninstall', {
          config: next,
          selection: { modules: (items || []).map((item) => item.key) },
          purge_data: false
        })
        ElMessage.success(payload.message || `${label}${action}完成`)
      } else {
        items.forEach((item) => enableMonitoringModule(next, item))
        const payload = await apiPost('/api/web/monitoring/install', {
          config: next,
          selection: { modules: collectMonitoringModuleKeys(items) },
          change_summary: `${action}${label}（环境 ${environment.name || environment.key} / 命名空间 ${next.stack.namespace}）`
        })
        ElMessage.success(payload.message || `${label}${action}完成`)
      }
      succeeded = true
      await loadData()
    } catch (error) {
      ElMessage.error(error.message || `${label}${action}失败`)
    } finally {
      bulkInstalling.value = false
      operatingGroupKey.value = ''
    }
    return succeeded
  }

  function openInstallDialog(item) {
    syncSelectedCommonEnvironmentDraft()
    installTarget.item = item
    installTarget.items = []
    installTarget.label = item?.name || item?.key || ''
    installTarget.mode = 'install'
    installTarget.subject = 'application'
    installTarget.busyKey = item?.key || ''
    installTarget.isApplication = true
    installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
    installDialogVisible.value = true
  }

  function openUninstallDialog(item, isApplication) {
    syncSelectedCommonEnvironmentDraft()
    installTarget.item = item
    installTarget.items = isApplication ? [] : [item]
    installTarget.label = isApplication ? (item?.name || item?.key || '') : (item?.label || item?.key || '')
    installTarget.mode = 'uninstall'
    installTarget.subject = isApplication ? 'application' : 'monitoring'
    installTarget.busyKey = item?.key || ''
    installTarget.isApplication = isApplication
    installTarget.environment = commonConfig.selectedEnvironment || commonConfig.environments[0]?.key || ''
    installDialogVisible.value = true
  }

  async function confirmInstallApplication() {
    if (!form.value || !installTarget.item) {
      return
    }
    const item = installTarget.item
    const action = item.built_in ? '安装/更新' : item.enabled ? '更新' : '安装'
    try {
      installSubmitting.value = true
      operatingKey.value = item.key
      const next = clone(form.value)
      applyCommonConfigToPayload(next)
      const environment = applyCommonEnvironmentToPayload(next, installTarget.environment)
      if (!environment) {
        ElMessage.warning('请先选择可用的部署环境')
        return
      }
      next.stack.namespace = environment.namespace || next.stack.namespace
      if (!next.stack.namespace) {
        ElMessage.warning(`环境 ${environment.name || environment.key} 还没有配置命名空间`)
        return
      }
      enableApplicationSpec(next, item.key)
      const payload = await apiPost('/api/web/monitoring/install', {
        config: next,
        selection: { applications: collectApplicationInstallKeys(item.key, next) },
        change_summary: `${action}应用 ${item.name}（环境 ${environment.name || environment.key} / 命名空间 ${next.stack.namespace}）`
      })
      installDialogVisible.value = false
      ElMessage.success(payload.message || `${item.name}${action}完成`)
      await loadData()
    } catch (error) {
      ElMessage.error(error.message || `${item.name}${action}失败`)
    } finally {
      installSubmitting.value = false
      operatingKey.value = ''
    }
  }

  async function confirmUninstallApplication() {
    if (!form.value || !installTarget.item) {
      return
    }
    const item = installTarget.item
    try {
      installSubmitting.value = true
      operatingKey.value = item.key
      const next = clone(form.value)
      applyCommonConfigToPayload(next)
      const environment = applyCommonEnvironmentToPayload(next, installTarget.environment)
      if (!environment) {
        ElMessage.warning('请先选择可用的部署环境')
        return
      }
      next.stack.namespace = environment.namespace || next.stack.namespace
      if (!next.stack.namespace) {
        ElMessage.warning(`环境 ${environment.name || environment.key} 还没有配置命名空间`)
        return
      }
      const payload = await apiPost('/api/web/monitoring/uninstall', {
        config: next,
        selection: { applications: [item.key] },
        purge_data: false
      })
      installDialogVisible.value = false
      ElMessage.success(payload.message || `${item.name}卸载完成`)
      await loadData()
    } catch (error) {
      ElMessage.error(error.message || `${item.name}卸载失败`)
    } finally {
      installSubmitting.value = false
      operatingKey.value = ''
    }
  }

  async function confirmEnvironmentAction() {
    if (installTarget.subject === 'monitoring') {
      const succeeded = await executeMonitoringCollection(
        installTarget.items, installTarget.label, installTarget.busyKey, installTarget.environment, installTarget.mode
      )
      if (succeeded) {
        installDialogVisible.value = false
      }
      return
    }
    if (installTarget.mode === 'uninstall') {
      await confirmUninstallApplication()
      return
    }
    await confirmInstallApplication()
  }

  function enableApplicationSpec(config, key, seen = new Set()) {
    if (seen.has(key)) {
      return
    }
    seen.add(key)
    const spec = resolveApplicationSpec(key, config)
    if (!spec) {
      return
    }
    ;(spec.dependencies || []).forEach((dependencyKey) => enableApplicationSpec(config, dependencyKey, seen))
    spec.enabled = true
    config.stack.applications[key] = compactApplicationSpec(spec)
  }

  return {
    installDialogVisible,
    installSubmitting,
    bulkInstalling,
    operatingKey,
    operatingGroupKey,
    installTarget,
    installEnvironmentSummary,
    installDialogTitle,
    installDialogConfirmText,
    installDialogHelpText,
    openInstallAllMonitoringDialog,
    installMonitoringGroup,
    installMonitoringItem,
    openInstallDialog,
    openUninstallDialog,
    confirmEnvironmentAction,
    enabledDeploymentCount,
    executeMonitoringCollection,
    enableApplicationSpec,
    collectApplicationInstallKeys
  }
}
