<template>
  <div class="page-stack">
    <SectionCard title="聚合路由" description="维护 Alertmanager 的分组、路由、接收器和抑制规则，保存后自动加载。">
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
        <el-skeleton :rows="12" animated />
      </div>

      <template v-else-if="modeSelection === 'form'">
        <el-form label-position="top">
          <div class="form-grid monitoring-form-grid monitoring-form-grid--three">
            <el-form-item label="默认接收器">
              <el-select v-model="config.alertmanager.default_receiver">
                <el-option v-for="item in config.alertmanager.receivers" :key="item.name" :label="item.name" :value="item.name" />
              </el-select>
            </el-form-item>
            <el-form-item label="恢复超时">
              <el-input v-model="config.alertmanager.resolve_timeout" placeholder="5m" />
            </el-form-item>
            <el-form-item label="分组标签">
              <el-select v-model="config.alertmanager.group_by" multiple filterable allow-create default-first-option>
                <el-option v-for="label in commonLabels" :key="label" :label="label" :value="label" />
              </el-select>
            </el-form-item>
            <el-form-item label="首次等待时间">
              <el-input v-model="config.alertmanager.group_wait" placeholder="30s" />
            </el-form-item>
            <el-form-item label="同组更新间隔">
              <el-input v-model="config.alertmanager.group_interval" placeholder="5m" />
            </el-form-item>
            <el-form-item label="重复通知间隔">
              <el-input v-model="config.alertmanager.repeat_interval" placeholder="4h" />
            </el-form-item>
          </div>
        </el-form>

        <div class="settings-subsection">
          <div class="table-toolbar">
            <div>
              <strong>接收器</strong>
              <span>默认接收器通常指向本程序的 /prometheusalert 接口。</span>
            </div>
            <el-button type="primary" @click="openReceiverDialog()">新增接收器</el-button>
          </div>
          <el-table :data="config.alertmanager.receivers" border>
            <el-table-column prop="name" label="名称" width="190" />
            <el-table-column prop="webhook_url" label="Webhook 地址" min-width="360" show-overflow-tooltip />
            <el-table-column label="发送恢复" width="110">
              <template #default="{ row }">{{ row.send_resolved ? '是' : '否' }}</template>
            </el-table-column>
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row, $index }">
                <el-button link type="primary" @click="openReceiverDialog(row, $index)">编辑</el-button>
                <el-button link type="danger" @click="removeReceiver($index)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <div class="settings-subsection">
          <div class="table-toolbar">
            <div>
              <strong>子路由</strong>
              <span>优先级数字越小越先匹配；关闭继续匹配后，命中即停止。</span>
            </div>
            <el-button type="primary" @click="openRouteDialog()">新增路由</el-button>
          </div>
          <el-table :data="sortedRoutes" border>
            <el-table-column prop="priority" label="优先级" width="90" />
            <el-table-column prop="name" label="路由名称" min-width="180" />
            <el-table-column label="匹配条件" min-width="280" show-overflow-tooltip>
              <template #default="{ row }">{{ matcherSummary(row.matchers) }}</template>
            </el-table-column>
            <el-table-column prop="receiver" label="接收器" width="170" />
            <el-table-column label="继续匹配" width="100">
              <template #default="{ row }">{{ row.continue ? '是' : '否' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="90">
              <template #default="{ row }"><el-tag :type="row.enabled ? 'success' : 'info'">{{ row.enabled ? '启用' : '停用' }}</el-tag></template>
            </el-table-column>
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row }">
                <el-button link type="primary" @click="openRouteDialog(row, routeIndex(row.id))">编辑</el-button>
                <el-button link type="danger" @click="removeRoute(routeIndex(row.id))">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <div class="settings-subsection">
          <div class="table-toolbar">
            <div>
              <strong>抑制规则</strong>
              <span>例如同一对象存在严重告警时，抑制对应的警告级别告警。</span>
            </div>
            <el-button type="primary" @click="openInhibitDialog()">新增抑制规则</el-button>
          </div>
          <el-table :data="config.alertmanager.inhibit_rules" border>
            <el-table-column prop="name" label="规则名称" min-width="220" />
            <el-table-column label="来源条件" min-width="220"><template #default="{ row }">{{ matcherSummary(row.source_matchers) }}</template></el-table-column>
            <el-table-column label="目标条件" min-width="220"><template #default="{ row }">{{ matcherSummary(row.target_matchers) }}</template></el-table-column>
            <el-table-column label="同对象标签" min-width="220"><template #default="{ row }">{{ (row.equal || []).join('、') || '-' }}</template></el-table-column>
            <el-table-column label="操作" width="140" fixed="right">
              <template #default="{ row, $index }">
                <el-button link type="primary" @click="openInhibitDialog(row, $index)">编辑</el-button>
                <el-button link type="danger" @click="removeInhibit($index)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </template>

      <template v-else>
        <el-alert title="YAML 模式会直接作为 alertmanager.yml 发布；请确保路由最终引用的接收器已经定义。" type="info" show-icon :closable="false" />
        <CodeEditorField
          v-model="config.alertmanager.raw_yaml"
          class="yaml-editor section-gap"
          language="yaml"
          min-height="620px"
          max-height="820px"
          placeholder="直接编辑 alertmanager.yml"
        />
      </template>
    </SectionCard>

    <el-dialog v-model="receiverDialogVisible" :title="editingReceiverIndex >= 0 ? '编辑接收器' : '新增接收器'" width="680px">
      <el-form label-position="top">
        <el-form-item label="接收器名称"><el-input v-model="receiverForm.name" /></el-form-item>
        <el-form-item label="Webhook 地址"><el-input v-model="receiverForm.webhook_url" /></el-form-item>
        <el-form-item label="发送恢复通知"><el-switch v-model="receiverForm.send_resolved" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="receiverDialogVisible = false">取消</el-button><el-button type="primary" @click="saveReceiver">确定</el-button></template>
    </el-dialog>

    <el-dialog v-model="routeDialogVisible" :title="editingRouteIndex >= 0 ? '编辑路由' : '新增路由'" width="820px">
      <el-form label-position="top">
        <div class="form-grid monitoring-form-grid">
          <el-form-item label="路由名称"><el-input v-model="routeForm.name" /></el-form-item>
          <el-form-item label="优先级"><el-input-number v-model="routeForm.priority" :min="1" :max="9999" style="width: 100%" /></el-form-item>
          <el-form-item label="接收器">
            <el-select v-model="routeForm.receiver"><el-option v-for="item in config?.alertmanager.receivers || []" :key="item.name" :label="item.name" :value="item.name" /></el-select>
          </el-form-item>
          <el-form-item label="启用路由"><el-switch v-model="routeForm.enabled" /></el-form-item>
          <el-form-item label="命中后继续匹配"><el-switch v-model="routeForm.continue" /></el-form-item>
        </div>
        <div class="table-toolbar table-toolbar--compact">
          <strong>标签匹配条件</strong>
          <el-button @click="routeForm.matchers.push(emptyMatcher())">添加条件</el-button>
        </div>
        <div v-for="(matcher, index) in routeForm.matchers" :key="index" class="matcher-row">
          <el-select v-model="matcher.label" filterable allow-create placeholder="标签名">
            <el-option v-for="label in commonLabels" :key="label" :label="label" :value="label" />
          </el-select>
          <el-select v-model="matcher.operator" placeholder="操作符">
            <el-option label="等于" value="=" /><el-option label="不等于" value="!=" /><el-option label="正则匹配" value="=~" /><el-option label="正则不匹配" value="!~" />
          </el-select>
          <el-input v-model="matcher.value" placeholder="匹配值" />
          <el-button type="danger" plain @click="routeForm.matchers.splice(index, 1)">删除</el-button>
        </div>
      </el-form>
      <template #footer><el-button @click="routeDialogVisible = false">取消</el-button><el-button type="primary" @click="saveRoute">确定</el-button></template>
    </el-dialog>

    <el-dialog v-model="inhibitDialogVisible" :title="editingInhibitIndex >= 0 ? '编辑抑制规则' : '新增抑制规则'" width="760px">
      <el-form label-position="top">
        <el-form-item label="规则名称"><el-input v-model="inhibitForm.name" /></el-form-item>
        <div class="form-grid monitoring-form-grid">
          <el-form-item label="来源级别"><el-select v-model="inhibitForm.sourceSeverity"><el-option label="严重" value="critical" /><el-option label="警告" value="warning" /></el-select></el-form-item>
          <el-form-item label="被抑制级别"><el-select v-model="inhibitForm.targetSeverity"><el-option label="警告" value="warning" /><el-option label="提示" value="info" /></el-select></el-form-item>
        </div>
        <el-form-item label="判断为同一对象的标签">
          <el-select v-model="inhibitForm.equal" multiple filterable allow-create default-first-option>
            <el-option v-for="label in commonLabels" :key="label" :label="label" :value="label" />
          </el-select>
        </el-form-item>
        <el-form-item label="启用规则"><el-switch v-model="inhibitForm.enabled" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="inhibitDialogVisible = false">取消</el-button><el-button type="primary" @click="saveInhibit">确定</el-button></template>
    </el-dialog>

    <el-drawer v-model="previewVisible" title="alertmanager.yml 预览" size="65%"><pre class="yaml-preview">{{ previewYAML }}</pre></el-drawer>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import CodeEditorField from '../../../components/CodeEditorField.vue'
import SectionCard from '../../../components/SectionCard.vue'

const commonLabels = ['alertname', 'severity', 'dimension', 'namespace', 'app', 'node', 'instance', 'pod', 'container', 'job']
const loading = ref(false)
const saving = ref(false)
const previewing = ref(false)
const config = ref(null)
const modeSelection = ref('form')
const previewVisible = ref(false)
const previewYAML = ref('')
const receiverDialogVisible = ref(false)
const routeDialogVisible = ref(false)
const inhibitDialogVisible = ref(false)
const editingReceiverIndex = ref(-1)
const editingRouteIndex = ref(-1)
const editingInhibitIndex = ref(-1)
const receiverForm = reactive(emptyReceiver())
const routeForm = reactive(emptyRoute())
const inhibitForm = reactive(emptyInhibit())

const sortedRoutes = computed(() => [...(config.value?.alertmanager.routes || [])].sort((a, b) => Number(a.priority || 0) - Number(b.priority || 0)))

function clone(value) { return JSON.parse(JSON.stringify(value)) }
function emptyReceiver() { return { name: '', webhook_url: '', send_resolved: true } }
function emptyMatcher() { return { label: 'severity', operator: '=', value: '' } }
function emptyRoute() { return { id: '', name: '', enabled: true, priority: 100, receiver: '', continue: false, matchers: [emptyMatcher()], group_by: [], group_wait: '', group_interval: '', repeat_interval: '' } }
function emptyInhibit() { return { id: '', name: '', enabled: true, sourceSeverity: 'critical', targetSeverity: 'warning', equal: ['alertname', 'namespace', 'app', 'instance'] } }

async function loadData() {
  try {
    loading.value = true
    const payload = await apiGet('/api/web/monitoring')
    config.value = clone(payload.config)
    modeSelection.value = config.value.alertmanager.mode || 'form'
  } catch (error) {
    ElMessage.error(error.message || '加载聚合路由失败')
  } finally { loading.value = false }
}

async function changeMode(nextMode) {
  if (!config.value) return
  if (nextMode === 'yaml' && !config.value.alertmanager.raw_yaml) {
    try {
      const payload = await apiPost('/api/web/monitoring/preview', config.value)
      config.value.alertmanager.raw_yaml = payload.bundle.alertmanager_yaml || ''
    } catch (error) {
      modeSelection.value = 'form'
      ElMessage.error(error.message || '生成 Alertmanager YAML 失败')
      return
    }
  }
  config.value.alertmanager.mode = nextMode
}

async function saveConfig() {
  try {
    saving.value = true
    config.value.alertmanager.mode = modeSelection.value
	const payload = await apiPost('/api/web/monitoring/apply', {
	  config: config.value,
	  change_summary: '更新 Alertmanager 聚合路由'
	})
    config.value = clone(payload.config)
    modeSelection.value = config.value.alertmanager.mode
	ElMessage.success(payload.message || '聚合路由已保存并生效')
  } catch (error) { ElMessage.error(error.message || '保存聚合路由失败') }
  finally { saving.value = false }
}

async function previewConfig() {
  try {
    previewing.value = true
    config.value.alertmanager.mode = modeSelection.value
    const payload = await apiPost('/api/web/monitoring/preview', config.value)
    previewYAML.value = payload.bundle.alertmanager_yaml || ''
    previewVisible.value = true
  } catch (error) { ElMessage.error(error.message || '预览配置失败') }
  finally { previewing.value = false }
}

function openReceiverDialog(row = null, index = -1) {
  editingReceiverIndex.value = index
  Object.assign(receiverForm, emptyReceiver(), row ? clone(row) : {})
  receiverDialogVisible.value = true
}

function saveReceiver() {
  if (!receiverForm.name.trim() || !receiverForm.webhook_url.trim()) { ElMessage.warning('名称和 Webhook 地址不能为空'); return }
  const item = clone(receiverForm)
  if (editingReceiverIndex.value >= 0) config.value.alertmanager.receivers.splice(editingReceiverIndex.value, 1, item)
  else config.value.alertmanager.receivers.push(item)
  if (!config.value.alertmanager.default_receiver) config.value.alertmanager.default_receiver = item.name
  receiverDialogVisible.value = false
}

async function removeReceiver(index) {
  const receiver = config.value.alertmanager.receivers[index]
  if (receiver.name === config.value.alertmanager.default_receiver) { ElMessage.warning('默认接收器不能删除'); return }
  try { await ElMessageBox.confirm('确认删除这个接收器吗？', '删除确认', { type: 'warning' }); config.value.alertmanager.receivers.splice(index, 1) } catch { /* 用户取消。 */ }
}

function openRouteDialog(row = null, index = -1) {
  editingRouteIndex.value = index
  Object.assign(routeForm, emptyRoute(), row ? clone(row) : {})
  routeForm.matchers = row?.matchers?.length ? clone(row.matchers) : [emptyMatcher()]
  routeForm.receiver = routeForm.receiver || config.value.alertmanager.default_receiver
  routeDialogVisible.value = true
}

function saveRoute() {
  if (!routeForm.name.trim() || !routeForm.receiver) { ElMessage.warning('路由名称和接收器不能为空'); return }
  const item = clone(routeForm)
  item.id = item.id || `route-${Date.now()}`
  item.matchers = item.matchers.filter((matcher) => matcher.label && matcher.value !== '')
  if (editingRouteIndex.value >= 0) config.value.alertmanager.routes.splice(editingRouteIndex.value, 1, item)
  else config.value.alertmanager.routes.push(item)
  routeDialogVisible.value = false
}

function routeIndex(id) { return config.value.alertmanager.routes.findIndex((item) => item.id === id) }
async function removeRoute(index) { try { await ElMessageBox.confirm('确认删除这条路由吗？', '删除确认', { type: 'warning' }); config.value.alertmanager.routes.splice(index, 1) } catch { /* 用户取消。 */ } }

function openInhibitDialog(row = null, index = -1) {
  editingInhibitIndex.value = index
  Object.assign(inhibitForm, emptyInhibit())
  if (row) {
    inhibitForm.id = row.id; inhibitForm.name = row.name; inhibitForm.enabled = row.enabled; inhibitForm.equal = clone(row.equal || [])
    inhibitForm.sourceSeverity = row.source_matchers?.find((item) => item.label === 'severity')?.value || 'critical'
    inhibitForm.targetSeverity = row.target_matchers?.find((item) => item.label === 'severity')?.value || 'warning'
  }
  inhibitDialogVisible.value = true
}

function saveInhibit() {
  if (!inhibitForm.name.trim()) { ElMessage.warning('请输入抑制规则名称'); return }
  const item = { id: inhibitForm.id || `inhibit-${Date.now()}`, name: inhibitForm.name, enabled: inhibitForm.enabled, source_matchers: [{ label: 'severity', operator: '=', value: inhibitForm.sourceSeverity }], target_matchers: [{ label: 'severity', operator: '=', value: inhibitForm.targetSeverity }], equal: clone(inhibitForm.equal) }
  if (editingInhibitIndex.value >= 0) config.value.alertmanager.inhibit_rules.splice(editingInhibitIndex.value, 1, item)
  else config.value.alertmanager.inhibit_rules.push(item)
  inhibitDialogVisible.value = false
}

async function removeInhibit(index) { try { await ElMessageBox.confirm('确认删除这条抑制规则吗？', '删除确认', { type: 'warning' }); config.value.alertmanager.inhibit_rules.splice(index, 1) } catch { /* 用户取消。 */ } }
function matcherSummary(matchers) { return (matchers || []).map((item) => `${item.label}${item.operator}${item.value}`).join('，') || '-' }

onMounted(loadData)
</script>
