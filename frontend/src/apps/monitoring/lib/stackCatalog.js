export function emptyResources() {
  return { request_cpu: '', request_memory: '', limit_cpu: '', limit_memory: '' }
}

export function clone(value) {
  return JSON.parse(JSON.stringify(value))
}

export function normalizeOptionValues(options) {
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

export function resolveRegistryImage(registry, image) {
  const normalizedRegistry = String(registry || '').trim().replace(/\/+$/, '')
  const normalizedImage = String(image || '').trim().replace(/^\/+/, '')
  if (!normalizedImage) {
    return ''
  }
  const firstPart = normalizedImage.split('/', 1)[0]
  if (normalizedImage.includes('/') && (firstPart.includes('.') || firstPart.includes(':') || firstPart === 'localhost')) {
    return normalizedImage
  }
  return normalizedRegistry ? `${normalizedRegistry}/${normalizedImage}` : normalizedImage
}

export function normalizeCommonEnvironmentDraft(input = {}, fallback = {}) {
  const database = input.database || {}
  const fallbackDatabase = fallback.database || {}
  return {
    key: String(input.key || fallback.key || '').trim(),
    name: String(input.name || fallback.name || '').trim(),
    namespace: String(input.namespace || fallback.namespace || '').trim(),
    controlPlaneURL: String(input.control_plane_url || input.controlPlaneURL || fallback.controlPlaneURL || '').trim(),
    imageRegistry: String(input.image_registry || input.imageRegistry || fallback.imageRegistry || '').trim(),
    imagePullSecret: String(input.image_pull_secret || input.imagePullSecret || fallback.imagePullSecret || '').trim(),
    storageClass: String(input.storage_class || input.storageClass || fallback.storageClass || '').trim(),
    serviceType: String(input.service_type || input.serviceType || fallback.serviceType || 'ClusterIP').trim() || 'ClusterIP',
    dbHost: String(database.host ?? input.dbHost ?? fallback.dbHost ?? '').trim(),
    dbPort: String(database.port ?? input.dbPort ?? fallback.dbPort ?? '3306').trim() || '3306',
    dbUser: String(database.user ?? input.dbUser ?? fallback.dbUser ?? 'root').trim() || 'root',
    dbPassword: String(database.password ?? input.dbPassword ?? fallback.dbPassword ?? '').trim(),
    nacosDBName: String(database.nacos_db_name ?? input.nacosDBName ?? fallback.nacosDBName ?? 'nacos').trim() || 'nacos',
    xxlJobDBName: String(database.xxljob_db_name ?? input.xxlJobDBName ?? fallback.xxlJobDBName ?? 'xxl_job').trim() || 'xxl_job',
    apolloConfigDBName: String(database.apollo_config_db_name ?? input.apolloConfigDBName ?? fallback.apolloConfigDBName ?? 'apolloconfigdb').trim() || 'apolloconfigdb',
    apolloPortalDBName: String(database.apollo_portal_db_name ?? input.apolloPortalDBName ?? fallback.apolloPortalDBName ?? 'apolloportaldb').trim() || 'apolloportaldb'
  }
}

export function buildLegacyCommonEnvironment(config = {}) {
  return normalizeCommonEnvironmentDraft({
    key: 'default',
    name: '默认环境',
    namespace: config?.stack?.common?.default_namespace || config?.stack?.namespace || '',
    control_plane_url: config?.stack?.control_plane_url || '',
    image_registry: config?.stack?.image_registry || '',
    image_pull_secret: config?.stack?.image_pull_secret || '',
    storage_class: config?.stack?.storage_class || '',
    service_type: config?.stack?.service_type || 'ClusterIP',
    database: config?.stack?.common?.database || {}
  })
}

export function readCommonEnvironmentProfiles(config = {}) {
  const environments = config?.stack?.common?.environments
  if (Array.isArray(environments) && environments.length) {
    return environments.map((item) => normalizeCommonEnvironmentDraft(item))
  }
  return [buildLegacyCommonEnvironment(config)]
}

export function sanitizeCommonEnvironmentDrafts(items = []) {
  const seen = new Set()
  return items.map((item, index) => {
    const environment = normalizeCommonEnvironmentDraft(item)
    environment.name = environment.name || `环境 ${index + 1}`
    const baseKey = normalizeKey(environment.key || environment.name) || `environment-${index + 1}`
    let key = baseKey
    let suffix = 2
    while (seen.has(key)) {
      key = `${baseKey}-${suffix}`
      suffix += 1
    }
    seen.add(key)
    environment.key = key
    return environment
  })
}

export function normalizeKey(value) {
  return String(value || '')
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
}

export function normalizeManifest(value) {
  const trimmed = String(value || '').trim()
  return trimmed ? `${trimmed}\n` : ''
}

export function parseMultilineList(value) {
  return String(value || '')
    .split(/[\n,;]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

export function isYAMLFile(file) {
  return /\.ya?ml$/i.test(file?.name || '')
}

export function detectStandardImportKey(lowerPath) {
  const patterns = [
    ['xxljob', ['xxljob', 'xxl-job']],
    ['vsftpd', ['vsftpd']],
    ['rabbitmq', ['rabbitmq']],
    ['zookeeper', ['zookeeper']],
    ['zkui', ['zkui']],
    ['storm', ['storm', 'nimbus', 'supervisor', 'storm-ui']],
    ['apollo', ['apollo']],
    ['nacos', ['nacos']],
    ['redis', ['redis']],
    ['nginx', ['nginx']]
  ]
  for (const [key, tokens] of patterns) {
    if (tokens.some((token) => lowerPath.includes(token))) {
      return key
    }
  }
  return ''
}

export function normalizeImportStem(value) {
  return String(value || '')
    .replace(/-(svc|service|cm|configmap|config|pvc|pv|secret|sa|rbac|deploy|deployment)$/i, '')
    .replace(/_(svc|service|cm|configmap|config|pvc|pv|secret|sa|rbac|deploy|deployment)$/i, '')
}

export function formatImportedName(value) {
  const normalized = String(value || '').replace(/[-_]+/g, ' ').trim()
  return normalized || '导入应用'
}

export async function joinImportGroupFiles(files) {
  const texts = []
  for (const file of files) {
    texts.push((await file.text()).trim())
  }
  return texts.filter(Boolean).join('\n---\n')
}
export function deploymentOperationText(value) {
  return { deploy: '安装/更新', 'dry-run': '环境预检', uninstall: '卸载' }[value] || value
}

export function deploymentStatusText(value) {
  return { success: '成功', failed: '失败', running: '执行中' }[value] || value
}

export function formatBeijingTime(value) {
  if (!value) {
    return '-'
  }
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(new Date(value))
}
