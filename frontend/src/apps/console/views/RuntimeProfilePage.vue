<template>
  <div class="page-stack">
    <SectionCard :title="pageTitle" description="一套告警配置对应一组命名空间策略，可单独关闭发送。">
      <div v-if="loading && !ready" class="console-loading">
        <el-skeleton :rows="10" animated />
      </div>

      <template v-else>
        <TemplateHelp :examples="examples" />

        <el-form :model="form" label-position="top" class="alert-config-form">
          <section class="config-section">
            <div class="config-section__heading">
              <h4>匹配规则</h4>
              <p>配置命中范围和优先级。数值越大，匹配时越先使用。</p>
            </div>
            <div class="config-grid config-grid--4">
              <el-form-item label="配置名称">
                <el-input v-model="form.name" placeholder="例如：UAT 飞书告警配置" />
              </el-form-item>
              <el-form-item label="命名空间">
                <el-select v-model="form.namespace" placeholder="请选择命名空间" filterable style="width: 100%;">
                  <el-option v-for="item in namespaceOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
                </el-select>
              </el-form-item>
              <el-form-item label="优先级">
                <el-input-number v-model="form.priority" :min="0" :step="10" controls-position="right" style="width: 100%;" />
                <div class="help-text">同优先级时按保存顺序匹配。</div>
              </el-form-item>
              <el-form-item label="启用状态">
                <el-switch v-model="form.enabled" active-text="已启用" inactive-text="已停用" />
              </el-form-item>
              <el-form-item label="标题前缀" class="config-grid__span-2">
                <el-input v-model="form.templateTitlePrefix" placeholder="例如：极兔 UAT" />
              </el-form-item>
              <el-form-item label="命中次数" class="config-grid__span-2">
                <el-input :model-value="String(form.hitCount)" disabled />
                <div class="help-text">统计当前保留历史中命中这套配置的次数。</div>
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>消息模板</h4>
              <p>正文会按飞书支持的 Markdown 语法渲染，# 标题会自动转换为加粗标题。</p>
            </div>
            <div class="config-grid">
              <el-form-item label="标题模板" class="full-width">
                <el-input v-model="form.messageTitleTemplate" type="textarea" :rows="3" resize="vertical" />
              </el-form-item>
              <el-form-item label="正文模板（支持 Markdown）" class="full-width">
                <el-input v-model="form.messageBodyTemplate" type="textarea" :rows="14" resize="vertical" />
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>定位链接</h4>
              <p>当前配置独立控制链接文本和“查看告警”按钮。</p>
            </div>
            <div class="config-grid config-grid--3">
              <el-form-item label="展示定位链接">
                <el-switch v-model="form.alertLinkEnabled" active-text="展示" inactive-text="隐藏" />
              </el-form-item>
              <el-form-item label="显示查看告警按钮">
                <el-switch v-model="form.showAlertButton" :disabled="!form.alertLinkEnabled" active-text="显示" inactive-text="隐藏" />
              </el-form-item>
              <el-form-item label="定位链接显示名称">
                <el-input v-model="form.alertLinkLabel" :disabled="!form.alertLinkEnabled" placeholder="例如：定位链接" />
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>颜色与接收器</h4>
              <p>颜色默认继承自默认告警配置；接收器可多选，未选择时使用已启用的默认接收器。</p>
            </div>
            <div class="config-grid config-grid--5">
              <el-form-item v-for="item in colorFields" :key="item.key" :label="item.label">
                <el-input v-model="item.value" placeholder="例如：red" />
              </el-form-item>
            </div>
            <div class="config-grid">
              <el-form-item label="通知接收器" class="full-width">
                <el-select v-model="form.receiverIds" multiple filterable clearable placeholder="留空时使用默认接收器" style="width: 100%;">
                  <el-option
                    v-for="item in receiverOptions"
                    :key="item.ID"
                    :label="`${item.Name}（${item.Type === 'feishu' ? '飞书' : '邮件'}）${item.Default ? ' · 默认' : ''}${item.Enabled ? '' : ' · 已停用'}`"
                    :value="item.ID"
                    :disabled="!item.Enabled"
                  />
                </el-select>
                <div class="help-text">可同时选择飞书和邮件。没有匹配项时，系统使用接收器管理中已启用的默认接收器。</div>
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>测试发送</h4>
              <p>使用已保存的当前配置验证模板和通知渠道。</p>
            </div>
            <el-alert
              v-if="isNew || !form.id"
              type="info"
              :closable="false"
              show-icon
              title="请先保存这套告警配置，保存成功后再进行测试发送。"
            />
            <TestSendPanel
              v-else
              :form="testForm"
              :receivers="receivers"
              :level-options="levelOptions"
              :status-options="statusOptions"
              :loading="sending"
              submit-label="使用当前配置发送"
              @submit="sendMessage"
            />
          </section>
        </el-form>

        <div class="inline-form__actions">
          <el-button @click="router.push('/template')">返回列表</el-button>
          <el-button v-if="!isNew" type="danger" plain :loading="deleting" @click="deleteProfile">删除配置</el-button>
          <el-button type="primary" :loading="saving" @click="saveProfile">保存配置</el-button>
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import TemplateHelp from '../../../components/TemplateHelp.vue'
import TestSendPanel from '../../../components/TestSendPanel.vue'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const saving = ref(false)
const deleting = ref(false)
const sending = ref(false)
const ready = ref(false)
const examples = ref([])
const colorFields = ref([])
const namespaceOptions = ref([])
const receiverOptions = ref([])
const receivers = ref([])
const levelOptions = ref([])
const statusOptions = ref([])
const profileIndex = ref(-1)

const form = reactive({
  id: '',
  hitCount: 0,
  name: '',
  priority: 0,
  enabled: true,
  namespace: '',
  templateTitlePrefix: '',
  messageTitleTemplate: '',
  messageBodyTemplate: '',
  showAlertButton: true,
  alertLinkEnabled: true,
  alertLinkLabel: '定位链接',
  receiverIds: []
})

const testForm = reactive({
  receiverName: '',
  title: '',
  content: '',
  level: 'warning',
  status: 'firing'
})

const isNew = computed(() => route.path.endsWith('/new'))
const pageTitle = computed(() => (isNew.value ? '新建告警配置' : '告警配置详情'))

function normalizeColorFields(items = []) {
  return items.map((item) => ({
    key: String(item.Name || '').replace('color_overrides.', ''),
    label: item.Label,
    value: item.Value || ''
  }))
}

async function loadData() {
  try {
    loading.value = true
    const path = isNew.value ? '/api/web/template/profile/new' : `/api/web/template/profile/${route.params.id}`
    const [payload, testPayload] = await Promise.all([
      apiGet(path),
      apiGet('/api/web/test')
    ])
    form.id = payload.ID || ''
    form.hitCount = payload.HitCount || 0
    form.name = payload.Name || ''
    form.priority = payload.Priority || 0
    form.enabled = Boolean(payload.Enabled)
    form.namespace = payload.Namespace || ''
    form.templateTitlePrefix = payload.TemplateTitlePrefix || ''
    form.messageTitleTemplate = payload.MessageTitleTemplate || ''
    form.messageBodyTemplate = payload.MessageBodyTemplate || ''
    form.showAlertButton = payload.ShowAlertButton !== false
    form.alertLinkEnabled = payload.AlertLinkEnabled !== false
    form.alertLinkLabel = payload.AlertLinkLabel || '定位链接'
    form.receiverIds = payload.ReceiverIDs || []
    profileIndex.value = payload.Index ?? -1
    examples.value = payload.VariableExamples || []
    colorFields.value = normalizeColorFields(payload.ColorOverrides)
    namespaceOptions.value = payload.NamespaceOptions || []
    receiverOptions.value = payload.ReceiverOptions || []
    receivers.value = testPayload.Receivers || []
    testForm.receiverName = testPayload.SelectedReceiver || receivers.value[0]?.ID || ''
    testForm.title = testPayload.TitleValue || ''
    testForm.content = testPayload.ContentValue || ''
    testForm.level = (testPayload.LevelOptions || []).find((item) => item.Selected)?.Value || 'warning'
    testForm.status = (testPayload.StatusOptions || []).find((item) => item.Selected)?.Value || 'firing'
    levelOptions.value = testPayload.LevelOptions || []
    statusOptions.value = testPayload.StatusOptions || []
    ready.value = true
  } catch (error) {
    ElMessage.error(error.message || '加载告警配置失败')
  } finally {
    loading.value = false
  }
}

async function saveProfile() {
  try {
    saving.value = true
    const colorOverrides = colorFields.value.reduce((acc, item) => {
      acc[item.key] = item.value
      return acc
    }, {})
    const payload = await apiPost('/api/web/template/profile/save', {
      index: isNew.value ? -1 : profileIndex.value,
      id: form.id,
      name: form.name,
      priority: form.priority,
      enabled: form.enabled,
      namespace: form.namespace,
      template_title_prefix: form.templateTitlePrefix,
      message_title_template: form.messageTitleTemplate,
      message_body_template: form.messageBodyTemplate,
      show_alert_button: form.showAlertButton,
      alert_link_enabled: form.alertLinkEnabled,
      alert_link_label: form.alertLinkLabel,
      color_overrides: colorOverrides,
      receiver_ids: form.receiverIds
    })
    ElMessage.success(payload.message || '告警配置已保存')
    router.push('/template')
  } catch (error) {
    ElMessage.error(error.message || '保存告警配置失败')
  } finally {
    saving.value = false
  }
}

async function sendMessage() {
  try {
    sending.value = true
    const payload = await apiPost('/api/web/test/send', {
      config_id: form.id,
      receiver_name: testForm.receiverName,
      title: testForm.title,
      content: testForm.content,
      level: testForm.level,
      status: testForm.status
    })
    ElMessage.success(payload.message || '测试消息已发送')
  } catch (error) {
    ElMessage.error(error.message || '发送测试消息失败')
  } finally {
    sending.value = false
  }
}

async function deleteProfile() {
  try {
    deleting.value = true
    await ElMessageBox.confirm('确认删除当前告警配置吗？', '删除确认', {
      type: 'warning'
    })
    const payload = await apiPost('/api/web/template/profile/delete', {
      index: profileIndex.value
    })
    ElMessage.success(payload.message || '告警配置已删除')
    router.push('/template')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(error.message || '删除告警配置失败')
    }
  } finally {
    deleting.value = false
  }
}

onMounted(loadData)
</script>
