import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiPost } from '../../../api/client'
import {
  clone,
  detectStandardImportKey,
  formatImportedName,
  isYAMLFile,
  joinImportGroupFiles,
  normalizeImportStem,
  normalizeKey
} from '../lib/stackCatalog'

// useYAMLImport 收口 YAML 导入：单文件导入到应用编辑器、整目录批量导入并自动
// 参数化。yamlUploadInput/directoryUploadInput 是模板 <input ref> 暴露给父组件。
export function useYAMLImport({ applicationEditor, form, catalog, resolveApplicationSpec, mergeApplicationSpec, loadData }) {
  const yamlUploadInput = ref(null)
  const directoryUploadInput = ref(null)
  const importingDirectory = ref(false)

  function triggerYAMLUpload() {
    yamlUploadInput.value?.click()
  }

  function triggerDirectoryUpload() {
    directoryUploadInput.value?.click()
  }

  async function handleYAMLFileChange(event) {
    const file = event.target?.files?.[0]
    if (!file || !applicationEditor.value) {
      return
    }
    try {
      const text = await file.text()
      applicationEditor.value.manifest = text
      if (applicationEditor.value.isNew && !applicationEditor.value.name) {
        const baseName = file.name.replace(/\.(yaml|yml)$/i, '')
        applicationEditor.value.name = baseName
        applicationEditor.value.key = normalizeKey(baseName)
      }
      ElMessage.success('YAML 已导入，可以继续识别参数或直接保存')
    } catch (error) {
      ElMessage.error(error.message || '读取 YAML 文件失败')
    } finally {
      event.target.value = ''
    }
  }

  function describeImportTarget(relativePath) {
    const normalized = String(relativePath || '').replace(/\\/g, '/')
    const lower = normalized.toLowerCase()
    const standardKey = detectStandardImportKey(lower)
    if (standardKey) {
      const standard = resolveApplicationSpec(standardKey) || catalog.value[standardKey]
      return {
        type: 'standard',
        key: standardKey,
        name: standard?.name || standardKey,
        category: standard?.category || '标准中间件',
        label: normalized
      }
    }

    const parts = normalized.split('/').filter(Boolean)
    const baseName = parts.at(-1)?.replace(/\.ya?ml$/i, '') || 'application'
    const parent = parts.at(-2) || parts.at(-3) || 'imported'
    const stem = normalizeImportStem(baseName)
    const key = normalizeKey(`${parent}-${stem}`) || normalizeKey(stem) || 'imported-app'
    return {
      type: 'custom',
      key,
      name: formatImportedName(stem || baseName),
      category: formatImportedName(parent),
      label: normalized
    }
  }

  function buildImportGroups(files) {
    const grouped = new Map()
    files.forEach((file) => {
      const relativePath = file.webkitRelativePath || file.name
      const descriptor = describeImportTarget(relativePath)
      const groupKey = descriptor.type === 'standard' ? `standard:${descriptor.key}` : `custom:${descriptor.key}`
      if (!grouped.has(groupKey)) {
        grouped.set(groupKey, { ...descriptor, files: [] })
      }
      grouped.get(groupKey).files.push(file)
    })
    return Array.from(grouped.values()).sort((left, right) => left.key.localeCompare(right.key, 'zh-CN'))
  }

  function buildImportedApplicationSpec(group, payload, config) {
    const imported = {
      key: group.key,
      name: group.name,
      category: group.category || '目录导入',
      description: `从目录导入：${group.label}${group.files?.length > 1 ? `（合并 ${group.files.length} 份 YAML）` : ''}`,
      built_in: group.type === 'standard',
      enabled: false,
      manifest: payload.manifest || '',
      parameters: payload.parameters || [],
      values: payload.values || {},
      dependencies: group.type === 'standard' ? (resolveApplicationSpec(group.key, config)?.dependencies || catalog.value[group.key]?.dependencies || []) : []
    }
    const existing = config?.stack?.applications?.[group.key]
    return mergeApplicationSpec(group.type === 'standard' ? (catalog.value[group.key] || {}) : (existing || {}), existing ? { ...existing, ...imported } : imported)
  }

  async function handleDirectoryFileChange(event) {
    const files = Array.from(event.target?.files || [])
    event.target.value = ''
    if (!files.length || !form.value) {
      return
    }

    const yamlFiles = files.filter(isYAMLFile)
    if (!yamlFiles.length) {
      ElMessage.warning('所选目录中没有找到 .yaml 或 .yml 文件')
      return
    }

    try {
      importingDirectory.value = true
      const groups = buildImportGroups(yamlFiles)
      const next = clone(form.value)
      next.stack.applications ||= {}
      const importedNames = []

      for (const group of groups) {
        const manifest = await joinImportGroupFiles(group.files)
        const payload = await apiPost('/api/web/monitoring/application/parameterize', { yaml: manifest })
        const spec = buildImportedApplicationSpec(group, payload, next)
        next.stack.applications[spec.key] = spec
        importedNames.push(spec.name || spec.key)
      }

      await apiPost('/api/web/monitoring/apply', {
        config: next,
        change_summary: `批量导入项目目录应用（${importedNames.length}项）`
      })
      ElMessage.success(`已导入 ${importedNames.length} 项应用目录`)
      await loadData()
    } catch (error) {
      ElMessage.error(error.message || '导入项目目录失败')
    } finally {
      importingDirectory.value = false
    }
  }

  return {
    yamlUploadInput,
    directoryUploadInput,
    importingDirectory,
    triggerYAMLUpload,
    triggerDirectoryUpload,
    handleYAMLFileChange,
    handleDirectoryFileChange
  }
}
