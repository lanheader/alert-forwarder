import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiPost } from '../../../api/client'
import { clone, normalizeKey, normalizeManifest, parseMultilineList } from '../lib/stackCatalog'

// useApplicationEditor 收口标准/自定义应用的编辑抽屉：编辑器状态、参数行增删、
// YAML 自动参数化、校验与保存，以及编辑器内的删除。依赖主组件的 form、
// resolveApplicationSpec、loadData 与 deleteCustomApplication；applicationEditor
// 需要暴露给文件导入簇（handleYAMLFileChange 等直接读写 manifest/name/key）。
export function useApplicationEditor({ form, resolveApplicationSpec, loadData, deleteCustomApplication }) {
  const applicationEditorVisible = ref(false)
  const appSaving = ref(false)
  const appValidating = ref(false)
  const parameterizing = ref(false)
  const applicationEditor = ref(null)

  const commonManagedParameterKeys = new Set([
    'namespace',
    'service_type',
    'storage_class',
    'db_host',
    'db_port',
    'db_user',
    'db_password',
    'image_registry',
    'image_pull_secret',
    'control_plane_url'
  ])

  const appSpecificCommonManagedKeys = {
    apollo: new Set(['config_db_name', 'portal_db_name']),
    nacos: new Set(['db_name']),
    xxljob: new Set(['db_name'])
  }

  function isCommonManagedBuiltInParameter(applicationKey, parameterKey) {
    const normalizedAppKey = String(applicationKey || '').trim()
    const normalizedKey = String(parameterKey || '').trim()
    if (!normalizedAppKey || !normalizedKey) {
      return false
    }
    if (normalizedAppKey === 'nginx' && normalizedKey === 'config_default_conf') {
      return true
    }
    if (commonManagedParameterKeys.has(normalizedKey)) {
      return true
    }
    return Boolean(appSpecificCommonManagedKeys[normalizedAppKey]?.has(normalizedKey))
  }

  const applicationEditorTitle = computed(() => {
    if (!applicationEditor.value) {
      return '应用配置'
    }
    if (applicationEditor.value.builtIn) {
      return `${applicationEditor.value.name || applicationEditor.value.key} 标准模板`
    }
    return applicationEditor.value.isNew ? '新增自定义应用' : `编辑 ${applicationEditor.value.name || applicationEditor.value.key}`
  })

  const applicationEditorVisibleParameters = computed(() => {
    const rows = applicationEditor.value?.parameters || []
    return rows
      .map((item, index) => {
        item.__editorIndex = index
        return item
      })
      .filter((item) => {
        if (!applicationEditor.value?.builtIn) {
          return true
        }
        return !isCommonManagedBuiltInParameter(applicationEditor.value?.key, item?.key)
      })
  })

  const nginxConfigParameter = computed(() => {
    if (!applicationEditor.value?.builtIn || applicationEditor.value?.key !== 'nginx') {
      return null
    }
    return applicationEditor.value.parameters.find((item) => String(item?.key || '').trim() === 'config_default_conf') || null
  })

  function toApplicationEditor(spec, meta) {
    const parameters = (spec.parameters || []).map((item) => ({
      key: item.key || '',
      label: item.label || '',
      type: item.type || 'text',
      description: item.description || '',
      default: item.default || '',
      required: Boolean(item.required),
      value: spec.values?.[item.key] ?? item.default ?? ''
    }))
    return {
      originalKey: meta.originalKey || spec.key || '',
      builtIn: Boolean(meta.builtIn),
      isNew: Boolean(meta.isNew),
      key: spec.key || '',
      name: spec.name || '',
      category: spec.category || '自定义应用',
      description: spec.description || '',
      enabled: Boolean(spec.enabled),
      dependenciesText: (spec.dependencies || []).join('\n'),
      manifest: spec.manifest || '',
      parameters,
      sharedDefaults: clone(meta.sharedDefaults || {})
    }
  }

  function openStandardEditor(key) {
    const spec = resolveApplicationSpec(key)
    if (!spec) {
      return
    }
    applicationEditor.value = toApplicationEditor(spec, {
      builtIn: true,
      isNew: false,
      originalKey: key,
      sharedDefaults: spec.shared_defaults || {}
    })
    applicationEditorVisible.value = true
  }

  function openCustomEditor(key = '') {
    if (key) {
      const spec = resolveApplicationSpec(key)
      if (!spec) {
        return
      }
      applicationEditor.value = toApplicationEditor(spec, {
        builtIn: false,
        isNew: false,
        originalKey: key,
        sharedDefaults: spec.shared_defaults || {}
      })
    } else {
      applicationEditor.value = {
        originalKey: '',
        builtIn: false,
        isNew: true,
        key: '',
        name: '',
        category: '自定义应用',
        description: '',
        enabled: false,
        dependenciesText: '',
        manifest: '',
        parameters: [],
        sharedDefaults: {}
      }
    }
    applicationEditorVisible.value = true
  }

  function addParameterRow() {
    if (!applicationEditor.value) {
      return
    }
    applicationEditor.value.parameters.push({
      key: '',
      label: '',
      type: 'text',
      description: '',
      default: '',
      required: false,
      value: ''
    })
  }

  function removeParameterRow(index) {
    if (!applicationEditor.value) {
      return
    }
    applicationEditor.value.parameters.splice(index, 1)
  }

  function buildApplicationSpecFromEditor(forceEnabled = false) {
    const source = clone(applicationEditor.value)
    const parameters = []
    const values = {}

    source.parameters.forEach((item) => {
      const key = normalizeKey(item.key)
      if (!key) {
        return
      }
      const parameter = {
        key,
        label: (item.label || key).trim(),
        type: (item.type || 'text').trim(),
        description: (item.description || '').trim(),
        default: (item.default || '').trim(),
        required: Boolean(item.required)
      }
      parameters.push(parameter)
      const currentValue = item.value == null ? '' : String(item.value).trim()
      const sharedValue = String(source.sharedDefaults?.[key] || '').trim()
      const parameterDefault = String(item.default || '').trim()
      if (currentValue !== '' && currentValue !== sharedValue && currentValue !== parameterDefault) {
        values[key] = currentValue
      }
    })

    return {
      key: normalizeKey(source.key),
      name: (source.name || '').trim(),
      category: (source.category || '').trim(),
      description: (source.description || '').trim(),
      built_in: Boolean(source.builtIn),
      enabled: forceEnabled ? true : Boolean(source.enabled),
      manifest: normalizeManifest(source.manifest),
      parameters,
      values,
      dependencies: parseMultilineList(source.dependenciesText)
    }
  }

  async function parameterizeEditorYAML() {
    if (!applicationEditor.value?.manifest?.trim()) {
      ElMessage.warning('请先粘贴或上传一份 YAML')
      return
    }
    try {
      parameterizing.value = true
      const payload = await apiPost('/api/web/monitoring/application/parameterize', {
        yaml: applicationEditor.value.manifest
      })
      applicationEditor.value.manifest = payload.manifest || applicationEditor.value.manifest
      applicationEditor.value.parameters = (payload.parameters || []).map((item) => ({
        key: item.key || '',
        label: item.label || '',
        type: item.type || 'text',
        description: item.description || '',
        default: item.default || '',
        required: Boolean(item.required),
        value: payload.values?.[item.key] ?? item.default ?? ''
      }))
      ElMessage.success('已识别常改字段，可以直接在配置面板里维护这些参数')
    } catch (error) {
      ElMessage.error(error.message || '自动识别参数失败')
    } finally {
      parameterizing.value = false
    }
  }

  async function validateApplicationEditor() {
    if (!applicationEditor.value || !form.value) {
      return
    }
    try {
      appValidating.value = true
      const draft = buildApplicationSpecFromEditor(true)
      const next = clone(form.value)
      if (applicationEditor.value.originalKey && applicationEditor.value.originalKey !== draft.key) {
        delete next.stack.applications[applicationEditor.value.originalKey]
      }
      next.stack.applications[draft.key] = draft
      await apiPost('/api/web/monitoring/preview', next)
      ElMessage.success('应用清单校验通过')
    } catch (error) {
      ElMessage.error(error.message || '应用清单校验失败')
    } finally {
      appValidating.value = false
    }
  }

  async function saveApplicationEditor() {
    if (!applicationEditor.value || !form.value) {
      return
    }
    try {
      appSaving.value = true
      const draft = buildApplicationSpecFromEditor(false)
      if (!draft.key) {
        ElMessage.warning('应用标识不能为空')
        return
      }
      if (!draft.name) {
        ElMessage.warning('应用名称不能为空')
        return
      }
      const next = clone(form.value)
      if (applicationEditor.value.originalKey && applicationEditor.value.originalKey !== draft.key) {
        delete next.stack.applications[applicationEditor.value.originalKey]
      }
      next.stack.applications[draft.key] = draft
      await apiPost('/api/web/monitoring/apply', {
        config: next,
        change_summary: applicationEditor.value.isNew ? `新增应用目录项 ${draft.name}` : `更新应用目录项 ${draft.name}`
      })
      applicationEditorVisible.value = false
      ElMessage.success('应用目录已保存')
      await loadData()
    } catch (error) {
      ElMessage.error(error.message || '保存应用目录失败')
    } finally {
      appSaving.value = false
    }
  }

  async function deleteCurrentEditorApplication() {
    if (!applicationEditor.value) {
      return
    }
    const spec = resolveApplicationSpec(applicationEditor.value.originalKey)
    if (spec) {
      await deleteCustomApplication(spec)
      applicationEditorVisible.value = false
    }
  }

  return {
    applicationEditorVisible,
    appSaving,
    appValidating,
    parameterizing,
    applicationEditor,
    applicationEditorTitle,
    applicationEditorVisibleParameters,
    nginxConfigParameter,
    openStandardEditor,
    openCustomEditor,
    addParameterRow,
    removeParameterRow,
    parameterizeEditorYAML,
    validateApplicationEditor,
    saveApplicationEditor,
    deleteCurrentEditorApplication
  }
}
