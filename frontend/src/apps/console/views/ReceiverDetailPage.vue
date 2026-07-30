<template>
  <div class="page-stack">
    <SectionCard :title="isNew ? '新增接收器' : '接收器详情'" description="通知凭据保存到运行时数据库，保存后立即生效。">
      <div v-if="loading" class="console-loading"><el-skeleton :rows="10" animated /></div>

      <el-form v-else :model="form" label-position="top" class="alert-config-form">
        <section class="config-section">
          <div class="config-section__heading">
            <h4>基础信息</h4>
            <p>默认接收器用于告警配置没有单独选择渠道时的兜底发送，可同时设置多个。</p>
          </div>
          <div class="config-grid config-grid--4">
            <el-form-item label="接收器名称">
              <el-input v-model="form.name" placeholder="例如：默认飞书" />
            </el-form-item>
            <el-form-item label="接收器类型">
              <el-select v-model="form.type" :disabled="!isNew" style="width: 100%;">
                <el-option label="飞书" value="feishu" />
                <el-option label="邮件" value="email" />
              </el-select>
            </el-form-item>
            <el-form-item label="请求超时">
              <el-input v-model="form.timeout" placeholder="例如：10s" />
            </el-form-item>
            <el-form-item label="运行状态">
              <div class="switch-row">
                <el-switch v-model="form.enabled" active-text="启用" inactive-text="停用" />
                <el-switch v-model="form.default" :disabled="!form.enabled" active-text="默认兜底" inactive-text="普通" />
              </div>
            </el-form-item>
          </div>
        </section>

        <section v-if="form.type === 'feishu'" class="config-section">
          <div class="config-section__heading">
            <h4>飞书机器人</h4>
            <p>填写自定义机器人的 Webhook；启用签名校验时同时填写 Secret。</p>
          </div>
          <div class="config-grid config-grid--2">
            <el-form-item label="Webhook 地址" class="full-width">
              <el-input v-model="form.webhook" type="textarea" :rows="3" placeholder="https://open.feishu.cn/open-apis/bot/v2/hook/..." />
            </el-form-item>
            <el-form-item label="签名 Secret">
              <el-input v-model="form.secret" show-password placeholder="未启用签名校验时留空" />
            </el-form-item>
            <el-form-item label="CA 文件">
              <el-input v-model="form.caFile" placeholder="可选，例如：/etc/ssl/custom-ca.pem" />
            </el-form-item>
            <el-form-item label="TLS 校验">
              <el-switch v-model="form.insecureSkipVerify" active-text="跳过证书校验" inactive-text="校验证书" />
            </el-form-item>
          </div>
        </section>

        <section v-else class="config-section">
          <div class="config-section__heading">
            <h4>邮件服务器</h4>
            <p>配置 SMTP 服务器、认证信息和收件人列表。</p>
          </div>
          <div class="config-grid config-grid--3">
            <el-form-item label="SMTP 地址"><el-input v-model="form.smtpHost" placeholder="smtp.example.com" /></el-form-item>
            <el-form-item label="SMTP 端口"><el-input-number v-model="form.smtpPort" :min="1" :max="65535" style="width: 100%;" /></el-form-item>
            <el-form-item label="启用 TLS"><el-switch v-model="form.smtpUseTLS" active-text="启用" inactive-text="关闭" /></el-form-item>
            <el-form-item label="用户名"><el-input v-model="form.smtpUsername" /></el-form-item>
            <el-form-item label="密码"><el-input v-model="form.smtpPassword" show-password /></el-form-item>
            <el-form-item label="发件人"><el-input v-model="form.smtpFrom" placeholder="alert@example.com" /></el-form-item>
            <el-form-item label="收件人" class="full-width">
              <el-input v-model="form.smtpToText" type="textarea" :rows="4" placeholder="每行一个邮箱，或使用逗号分隔" />
            </el-form-item>
          </div>
        </section>

        <div class="inline-form__actions">
          <el-button @click="router.push('/receivers')">返回列表</el-button>
          <el-button v-if="!isNew" type="danger" plain :loading="deleting" @click="remove">删除接收器</el-button>
          <el-button type="primary" :loading="saving" @click="save">保存接收器</el-button>
        </div>
      </el-form>
    </SectionCard>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { apiGet, apiPost } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const saving = ref(false)
const deleting = ref(false)
const isNew = computed(() => route.path.endsWith('/new'))

const form = reactive({
  id: '', name: '', type: 'feishu', enabled: true, default: false, timeout: '10s',
  webhook: '', secret: '', insecureSkipVerify: false, caFile: '',
  smtpHost: '', smtpPort: 465, smtpUsername: '', smtpPassword: '', smtpFrom: '', smtpToText: '', smtpUseTLS: true
})

function splitAddresses(value) {
  return String(value || '').split(/[\n,;]+/).map((item) => item.trim()).filter(Boolean)
}

function applyPayload(payload) {
  form.id = payload.id || ''
  form.name = payload.name || ''
  form.type = payload.type || 'feishu'
  form.enabled = payload.enabled !== false
  form.default = Boolean(payload.default)
  form.timeout = payload.timeout || '10s'
  form.webhook = payload.webhook || ''
  form.secret = payload.secret || ''
  form.insecureSkipVerify = Boolean(payload.insecure_skip_verify)
  form.caFile = payload.ca_file || ''
  form.smtpHost = payload.smtp_host || ''
  form.smtpPort = payload.smtp_port || 465
  form.smtpUsername = payload.smtp_username || ''
  form.smtpPassword = payload.smtp_password || ''
  form.smtpFrom = payload.smtp_from || ''
  form.smtpToText = (payload.smtp_to || []).join('\n')
  form.smtpUseTLS = payload.smtp_use_tls !== false
}

function buildPayload() {
  return {
    id: form.id, name: form.name, type: form.type, enabled: form.enabled, default: form.default,
    timeout: form.timeout, webhook: form.webhook, secret: form.secret,
    insecure_skip_verify: form.insecureSkipVerify, ca_file: form.caFile,
    smtp_host: form.smtpHost, smtp_port: form.smtpPort, smtp_username: form.smtpUsername,
    smtp_password: form.smtpPassword, smtp_from: form.smtpFrom, smtp_to: splitAddresses(form.smtpToText),
    smtp_use_tls: form.smtpUseTLS
  }
}

async function loadData() {
  try {
    loading.value = true
    const path = isNew.value ? '/api/web/receivers/new' : `/api/web/receivers/${encodeURIComponent(route.params.id)}`
    applyPayload(await apiGet(path))
  } catch (error) {
    ElMessage.error(error.message || '加载接收器失败')
  } finally {
    loading.value = false
  }
}

async function save() {
  try {
    saving.value = true
    const payload = await apiPost('/api/web/receivers/save', buildPayload())
    ElMessage.success(payload.message || '接收器已保存')
    router.push('/receivers')
  } catch (error) {
    ElMessage.error(error.message || '保存接收器失败')
  } finally {
    saving.value = false
  }
}

async function remove() {
  try {
    await ElMessageBox.confirm(`确认删除接收器“${form.name}”吗？`, '删除确认', { type: 'warning' })
    deleting.value = true
    const payload = await apiPost('/api/web/receivers/delete', { id: form.id })
    ElMessage.success(payload.message || '接收器已删除')
    router.push('/receivers')
  } catch (error) {
    if (error !== 'cancel') ElMessage.error(error.message || '删除接收器失败')
  } finally {
    deleting.value = false
  }
}

onMounted(loadData)

watch(() => form.enabled, (enabled) => {
  if (!enabled) form.default = false
})
</script>
