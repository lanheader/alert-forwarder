import { clone, resolveRegistryImage } from '../lib/stackCatalog'

// useApplicationSpec 收口应用目录的纯领域规则：把目录基线与用户已保存配置合并、
// 解析共享默认值、压缩持久化值、兼容旧版内置参数，以及统计已启用应用。这些函数
// 无副作用，只依赖 form/catalog 与环境的 resolveConfiguredCommonEnvironment。
export function useApplicationSpec({ form, catalog, resolveConfiguredCommonEnvironment }) {
  function shouldDropLegacyBuiltinParameter(applicationKey, key) {
    if (applicationKey !== 'apollo') {
      return false
    }
    return ['image', 'config_db', 'portal_db', 'db_password_secret', 'config_db_url', 'portal_db_url'].includes(String(key || '').trim())
  }

  function shouldUseCatalogManifest(key, overrideManifest) {
    const raw = String(overrideManifest || '')
    if (!raw.trim()) {
      return true
    }
    if (key === 'apollo') {
      return raw.includes('{{APP_PARAM:config_db_url}}')
        || raw.includes('{{APP_PARAM:portal_db_url}}')
        || raw.includes('apolloconfig/apollo-adminservice:2.3.0')
        || raw.includes('apolloconfig/apollo-configservice:2.3.0')
        || raw.includes('apolloconfig/apollo-portal:2.3.0')
    }
    if (key === 'nacos') {
      return (raw.includes('{{APP_PARAM:nacos_servers}}')
        || raw.includes('MYSQL_SERVICE_HOST')
        || raw.includes('MYSQL_SERVICE_PASSWORD'))
        && !raw.includes('configMapKeyRef')
    }
    if (key === 'rabbitmq') {
      return !raw.includes('rabbitmq-headless') || !raw.includes('15692')
    }
    if (key === 'redis') {
      return !raw.includes('redis-headless')
    }
    if (key === 'zookeeper') {
      return !raw.includes('zookeeper-headless') || !raw.includes('/start-zookeeper')
    }
    if (key === 'nginx') {
      return !raw.includes('{{APP_PARAM:config_default_conf}}')
    }
    if (key === 'storm') {
      return !raw.includes('storm-nimbus-headless') || !raw.includes('storm-config')
    }
    if (key === 'xxljob') {
      return raw.includes('name: PARAMS')
    }
    return false
  }

  function resolveSharedApplicationValues(applicationKey, config = form.value) {
    const environment = resolveConfiguredCommonEnvironment(config?.stack?.common)
    const database = environment?.database || {}
    const values = {}
    if (environment?.namespace) values.namespace = environment.namespace
    if (environment?.service_type) values.service_type = environment.service_type
    if (environment?.storage_class) values.storage_class = environment.storage_class
    if (environment?.control_plane_url) values.control_plane_url = environment.control_plane_url
    if (environment?.image_registry) values.image_registry = environment.image_registry
    if (environment?.image_pull_secret) values.image_pull_secret = environment.image_pull_secret
    const spec = catalog.value[applicationKey] || config?.stack?.applications?.[applicationKey]
    ;(spec?.parameters || []).forEach((item) => {
      const key = String(item?.key || '').trim()
      if (!key || (key !== 'image' && !key.endsWith('_image'))) {
        return
      }
      const current = config?.stack?.applications?.[applicationKey]?.values?.[key] || spec?.values?.[key] || item?.default || ''
      const resolved = resolveRegistryImage(environment?.image_registry, current)
      if (resolved) {
        values[key] = resolved
      }
    })
    if (database.host) values.db_host = database.host
    if (database.port) values.db_port = database.port
    if (database.user) values.db_user = database.user
    if (database.password) values.db_password = database.password
    if (applicationKey === 'nacos' && database.nacos_db_name) {
      values.db_name = database.nacos_db_name
    }
    if (applicationKey === 'xxljob' && database.xxljob_db_name) {
      values.db_name = database.xxljob_db_name
    }
    if (applicationKey === 'apollo') {
      if (database.apollo_config_db_name) values.config_db_name = database.apollo_config_db_name
      if (database.apollo_portal_db_name) values.portal_db_name = database.apollo_portal_db_name
    }
    if (applicationKey === 'zkui' || applicationKey === 'storm') {
      const namespace = environment?.namespace || config?.stack?.namespace || 'default'
      values.zookeeper_address = [0, 1, 2]
        .map((index) => `zookeeper-${index}.zookeeper-headless.${namespace}.svc.cluster.local:2181`)
        .join(',')
    }
    return values
  }

  function mergeApplicationParameters(applicationKey, baseParameters, overrideParameters) {
    const merged = []
    const seen = new Map()
    const allowed = new Set()

    baseParameters.forEach((item) => {
      if (!item?.key) return
      allowed.add(item.key)
      seen.set(item.key, clone(item))
    })
    overrideParameters.forEach((item) => {
      if (!item?.key) return
      if (!allowed.has(item.key)) {
        if (shouldDropLegacyBuiltinParameter(applicationKey, item.key)) return
        return
      }
      if (seen.has(item.key)) {
        seen.set(item.key, { ...seen.get(item.key), ...clone(item) })
        return
      }
      seen.set(item.key, clone(item))
    })

    baseParameters.forEach((item) => {
      if (item?.key && seen.has(item.key)) {
        merged.push(seen.get(item.key))
        seen.delete(item.key)
      }
    })
    overrideParameters.forEach((item) => {
      if (item?.key && seen.has(item.key)) {
        merged.push(seen.get(item.key))
        seen.delete(item.key)
      }
    })
    return merged
  }

  function mergeApplicationSpec(base, override, config = form.value) {
    const merged = clone(base || {})
    if (override) {
      Object.assign(merged, clone(override))
    }
    merged.key = override?.key || base?.key || ''
    merged.name = override?.name || base?.name || merged.key
    merged.category = override?.category || base?.category || '自定义应用'
    merged.description = override?.description || base?.description || ''
    merged.built_in = override?.built_in ?? base?.built_in ?? false
    merged.enabled = Boolean(override?.enabled ?? base?.enabled)
    merged.manifest = shouldUseCatalogManifest(merged.key, override?.manifest)
      ? (base?.manifest || '')
      : (override?.manifest || base?.manifest || '')
    merged.dependencies = Array.from(new Set([...(base?.dependencies || []), ...(override?.dependencies || [])].filter(Boolean)))
    merged.parameters = mergeApplicationParameters(merged.key, base?.parameters || [], override?.parameters || [])
    merged.shared_defaults = resolveSharedApplicationValues(merged.key, config)
    merged.values = { ...(base?.values || {}), ...(merged.shared_defaults || {}), ...(override?.values || {}) }
    return merged
  }

  function compactApplicationSpec(spec) {
    const next = clone(spec || {})
    const sharedDefaults = next.shared_defaults || {}
    const parameterDefaults = Object.fromEntries((next.parameters || []).map((item) => [item.key, String(item.default ?? '').trim()]))
    const values = {}
    Object.entries(next.values || {}).forEach(([key, value]) => {
      const currentValue = String(value ?? '').trim()
      if (!currentValue) {
        return
      }
      const sharedValue = String(sharedDefaults[key] ?? '').trim()
      const parameterDefault = String(parameterDefaults[key] ?? '').trim()
      if (currentValue !== sharedValue && currentValue !== parameterDefault) {
        values[key] = currentValue
      }
    })
    next.values = values
    delete next.shared_defaults
    return next
  }

  function resolveApplicationSpec(key, config = form.value) {
    const saved = config?.stack?.applications?.[key]
    const base = catalog.value[key]
    if (base) {
      return mergeApplicationSpec(base, saved, config)
    }
    return saved ? mergeApplicationSpec(saved, saved, config) : null
  }

  function countEnabledApplications(config) {
    if (!config?.stack?.applications) {
      return 0
    }
    return Object.values(config.stack.applications).filter((item) => item?.enabled).length
  }

  return {
    resolveApplicationSpec,
    resolveSharedApplicationValues,
    mergeApplicationSpec,
    compactApplicationSpec,
    mergeApplicationParameters,
    shouldDropLegacyBuiltinParameter,
    shouldUseCatalogManifest,
    countEnabledApplications
  }
}
