<template>
  <div class="page-stack">
    <SectionCard title="默认告警配置" description="未命中命名空间配置时，所有告警都会回退到这里。">
      <div v-if="loading && !ready" class="console-loading">
        <el-skeleton :rows="10" animated />
      </div>

      <template v-else>
        <TemplateHelp :examples="examples" />

        <el-form :model="form" label-position="top" class="alert-config-form">
          <section class="config-section">
            <div class="config-section__heading">
              <h4>基础策略</h4>
              <p>未命中任何命名空间配置时使用这套兜底策略。</p>
            </div>
            <div class="config-grid config-grid--4">
              <el-form-item label="启用状态">
                <el-switch v-model="form.defaultEnabled" active-text="已启用" inactive-text="已停用" />
                <div class="help-text">关闭后，未匹配告警不再发送。</div>
              </el-form-item>
              <el-form-item label="命中次数">
                <el-input :model-value="String(form.hitCount)" disabled />
              </el-form-item>
              <el-form-item label="标题前缀">
                <el-input v-model="form.templateTitlePrefix" placeholder="例如：极兔项目 UAT" />
              </el-form-item>
              <el-form-item label="历史保留天数">
                <el-input-number v-model="form.retentionDays" :min="1" :step="1" controls-position="right" style="width: 100%;" />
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
              <p>默认配置独立控制链接文本和“查看告警”按钮。</p>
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
              <h4>告警颜色</h4>
              <p>飞书卡片头部颜色按照告警级别和恢复状态匹配。</p>
            </div>
            <div class="config-grid config-grid--5">
              <el-form-item v-for="item in colorFields" :key="item.key" :label="item.label">
                <el-input v-model="item.value" placeholder="例如：red" />
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>测试消息默认值</h4>
              <p>用于告警配置列表和详情页的测试发送表单。</p>
            </div>
            <div class="config-grid config-grid--2">
              <el-form-item label="默认标题">
                <el-input v-model="form.testTitle" />
              </el-form-item>
              <el-form-item label="默认内容">
                <el-input v-model="form.testContent" type="textarea" :rows="4" />
              </el-form-item>
              <el-form-item label="默认级别">
                <el-select v-model="form.testLevel" style="width: 100%;">
                  <el-option v-for="item in levelOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
                </el-select>
              </el-form-item>
              <el-form-item label="默认状态">
                <el-select v-model="form.testStatus" style="width: 100%;">
                  <el-option v-for="item in statusOptions" :key="item.Value" :label="item.Label" :value="item.Value" />
                </el-select>
              </el-form-item>
            </div>
          </section>

          <section class="config-section">
            <div class="config-section__heading">
              <h4>测试发送</h4>
              <p>使用默认配置验证模板和通知渠道。</p>
            </div>
            <TestSendPanel
              :form="testForm"
              :receivers="receivers"
              :level-options="levelOptions"
              :status-options="statusOptions"
              :loading="sending"
              submit-label="使用默认配置发送"
              @submit="sendMessage"
            />
          </section>
        </el-form>

        <div class="inline-form__actions">
          <el-button @click="router.push('/template')">返回列表</el-button>
          <el-button type="primary" :loading="saving" @click="saveConfig">保存默认配置</el-button>
        </div>
      </template>
    </SectionCard>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import TemplateHelp from '../../../components/TemplateHelp.vue'
import TestSendPanel from '../../../components/TestSendPanel.vue'

const router = useRouter()
const loading = ref(false)
const saving = ref(false)
const ready = ref(false)
const examples = ref([])
const levelOptions = ref([])
const statusOptions = ref([])
const colorFields = ref([])
const sending = ref(false)
const receivers = ref([])

const form = reactive({
  defaultEnabled: true,
  hitCount: 0,
  templateTitlePrefix: '',
  retentionDays: 15,
  messageTitleTemplate: '',
  messageBodyTemplate: '',
  showAlertButton: true,
  alertLinkEnabled: true,
  alertLinkLabel: '定位链接',
  testTitle: '',
  testContent: '',
  testLevel: 'warning',
  testStatus: 'firing'
})

const testForm = reactive({
  receiverName: '',
  title: '',
  content: '',
  level: 'warning',
  status: 'firing'
})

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
    const [payload, testPayload] = await Promise.all([
      apiGet('/api/web/template/default'),
      apiGet('/api/web/test')
    ])
    form.defaultEnabled = payload.DefaultEnabled !== false
    form.hitCount = payload.HitCount || 0
    form.templateTitlePrefix = payload.TemplateTitlePrefix || ''
    form.retentionDays = payload.RetentionDays || 15
    form.messageTitleTemplate = payload.MessageTitleTemplate || ''
    form.messageBodyTemplate = payload.MessageBodyTemplate || ''
    form.showAlertButton = payload.ShowAlertButton !== false
    form.alertLinkEnabled = payload.AlertLinkEnabled !== false
    form.alertLinkLabel = payload.AlertLinkLabel || '定位链接'
    form.testTitle = payload.TestMessageTitle || ''
    form.testContent = payload.TestMessageContent || ''
    form.testLevel = (payload.LevelOptions || []).find((item) => item.Selected)?.Value || 'warning'
    form.testStatus = (payload.StatusOptions || []).find((item) => item.Selected)?.Value || 'firing'
    examples.value = payload.VariableExamples || []
    levelOptions.value = payload.LevelOptions || []
    statusOptions.value = payload.StatusOptions || []
    colorFields.value = normalizeColorFields(payload.ColorOverrides)
    receivers.value = testPayload.Receivers || []
    testForm.receiverName = testPayload.SelectedReceiver || receivers.value[0]?.Name || ''
    testForm.title = testPayload.TitleValue || ''
    testForm.content = testPayload.ContentValue || ''
    testForm.level = (testPayload.LevelOptions || []).find((item) => item.Selected)?.Value || 'warning'
    testForm.status = (testPayload.StatusOptions || []).find((item) => item.Selected)?.Value || 'firing'
    ready.value = true
  } catch (error) {
    ElMessage.error(error.message || '加载默认告警配置失败')
  } finally {
    loading.value = false
  }
}

async function saveConfig() {
  try {
    saving.value = true
    const colorOverrides = colorFields.value.reduce((acc, item) => {
      acc[item.key] = item.value
      return acc
    }, {})
    const payload = await apiPost('/api/web/template/default', {
      default_enabled: form.defaultEnabled,
      template_title_prefix: form.templateTitlePrefix,
      message_title_template: form.messageTitleTemplate,
      message_body_template: form.messageBodyTemplate,
      show_alert_button: form.showAlertButton,
      alert_link_enabled: form.alertLinkEnabled,
      alert_link_label: form.alertLinkLabel,
      color_overrides: colorOverrides,
      retention_days: form.retentionDays,
      test_message_defaults: {
        title: form.testTitle,
        content: form.testContent,
        level: form.testLevel,
        status: form.testStatus
      }
    })
    ElMessage.success(payload.message || '默认告警配置已保存')
    await loadData()
  } catch (error) {
    ElMessage.error(error.message || '保存默认告警配置失败')
  } finally {
    saving.value = false
  }
}

async function sendMessage() {
  try {
    sending.value = true
    const payload = await apiPost('/api/web/test/send', {
      config_id: '__default__',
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

onMounted(loadData)
</script>
