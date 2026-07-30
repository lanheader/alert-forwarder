<template>
  <div class="page-stack">
    <div class="page-toolbar">
      <div class="page-toolbar__meta">事件 ID：{{ detail?.EventID || route.params.id }}</div>
      <el-button @click="router.push('/history')">返回列表</el-button>
    </div>

    <SectionCard title="基础信息" description="概览本条告警的来源、范围、状态和关键说明。">
      <div v-if="loading && !detail" class="console-loading">
        <el-skeleton :rows="8" animated />
      </div>
      <el-descriptions v-else-if="detail" :column="2" border>
        <el-descriptions-item label="请求 ID">{{ detail.RequestID }}</el-descriptions-item>
        <el-descriptions-item label="来源">{{ detail.Source }}</el-descriptions-item>
        <el-descriptions-item label="告警配置">{{ detail.ConfigName }}</el-descriptions-item>
        <el-descriptions-item label="创建时间">{{ detail.CreatedAt }}</el-descriptions-item>
        <el-descriptions-item label="规则名">{{ detail.AlertName }}</el-descriptions-item>
        <el-descriptions-item label="级别">
          <StatusPill :value="detail.Level" />
        </el-descriptions-item>
        <el-descriptions-item label="状态">
          <StatusPill :value="detail.Status" />
        </el-descriptions-item>
        <el-descriptions-item label="集群">{{ detail.Cluster }}</el-descriptions-item>
        <el-descriptions-item label="命名空间">{{ detail.Namespace }}</el-descriptions-item>
        <el-descriptions-item label="应用">{{ detail.App }}</el-descriptions-item>
        <el-descriptions-item label="实例">{{ detail.Instance }}</el-descriptions-item>
        <el-descriptions-item label="开始时间">{{ detail.StartsAt }}</el-descriptions-item>
        <el-descriptions-item label="结束时间">{{ detail.EndsAt }}</el-descriptions-item>
        <el-descriptions-item label="摘要" :span="2">{{ detail.Summary }}</el-descriptions-item>
        <el-descriptions-item label="详情" :span="2">{{ detail.Description }}</el-descriptions-item>
        <el-descriptions-item label="定位链接" :span="2">
          <el-link v-if="detail.GeneratorURL && detail.GeneratorURL !== '-'" :href="detail.GeneratorURL" target="_blank" type="primary">
            打开告警链接
          </el-link>
          <span v-else>-</span>
        </el-descriptions-item>
      </el-descriptions>
    </SectionCard>

    <SectionCard title="投递结果" description="查看各渠道的投递结果、失败信息和最终发送 payload。">
      <el-empty v-if="detail && !detail.Attempts?.length" description="当前没有投递明细" class="page-empty" />
      <el-table v-else-if="detail" :data="detail.Attempts" border>
        <el-table-column prop="DeliveredAt" label="投递时间" width="180" />
        <el-table-column prop="Provider" label="渠道类型" width="100" />
        <el-table-column prop="Receiver" label="接收器" min-width="160" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <StatusPill :value="row.Status" />
          </template>
        </el-table-column>
        <el-table-column prop="Error" label="失败信息" min-width="220" show-overflow-tooltip />
      </el-table>
      <el-alert
        v-if="detail?.ErrorMessages?.length"
        type="error"
        show-icon
        :closable="false"
        style="margin-top: 16px;"
      >
        <template #title>失败原因汇总</template>
        <div v-for="item in detail.ErrorMessages" :key="item">{{ item }}</div>
      </el-alert>
    </SectionCard>

    <div v-if="detail" class="detail-grid">
      <SectionCard title="原始标签" description="Alertmanager 聚合后的公共标签或首条标签内容。">
        <JsonViewer :content="detail.RawLabelsJSON" />
      </SectionCard>
      <SectionCard title="原始注解" description="原始 summary、description 等注解内容。">
        <JsonViewer :content="detail.RawAnnotationsJSON" />
      </SectionCard>
    </div>

    <SectionCard v-if="detail" title="原始 Webhook 请求体" description="完整保留 Alertmanager 发出的原始 JSON 数据。">
      <JsonViewer :content="detail.RawPayloadJSON" />
    </SectionCard>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { apiGet } from '../../../api/client'
import SectionCard from '../../../components/SectionCard.vue'
import StatusPill from '../../../components/StatusPill.vue'
import JsonViewer from '../../../components/JsonViewer.vue'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const detail = ref(null)

async function loadData() {
  try {
    loading.value = true
    detail.value = await apiGet(`/api/web/history/${route.params.id}`)
  } catch (error) {
    ElMessage.error(error.message || '加载历史详情失败')
  } finally {
    loading.value = false
  }
}

onMounted(loadData)
</script>
