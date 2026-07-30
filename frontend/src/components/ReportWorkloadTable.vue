<template>
  <el-empty v-if="!rows?.length" description="暂无工作负载数据" class="page-empty" />
  <el-table v-else :data="rows" border size="small" table-layout="fixed">
    <el-table-column prop="Name" :label="nameLabel" fixed="left" min-width="210" show-overflow-tooltip />
    <el-table-column prop="Namespace" label="命名空间" width="150" show-overflow-tooltip />
    <el-table-column prop="Kind" label="类型" width="108" />
    <el-table-column label="副本" width="84" align="center">
      <template #default="{ row }">{{ row.Available }}/{{ row.Desired }}</template>
    </el-table-column>
    <el-table-column prop="PodCount" label="Pod" width="70" align="center" />
    <el-table-column prop="RestartCount" label="累计重启" width="92" align="center" />
    <el-table-column label="最近一次重启" min-width="210">
      <template #default="{ row }">
        <div class="multi-line-cell">{{ row.LastRestartAt }}
{{ row.LastRestartReason }}</div>
      </template>
    </el-table-column>
    <el-table-column prop="Uptime" label="稳定运行" width="110" />
    <el-table-column label="CPU（使用 / 配置）" min-width="190">
      <template #default="{ row }"><div class="multi-line-cell">{{ row.CPU }}</div></template>
    </el-table-column>
    <el-table-column label="内存（使用 / 配置）" min-width="210">
      <template #default="{ row }"><div class="multi-line-cell">{{ row.Memory }}</div></template>
    </el-table-column>
    <el-table-column label="PVC 使用情况" min-width="260">
      <template #default="{ row }"><div class="multi-line-cell">{{ row.PVC }}</div></template>
    </el-table-column>
    <el-table-column label="状态" width="90" fixed="right">
      <template #default="{ row }"><StatusPill :value="row.Status" /></template>
    </el-table-column>
  </el-table>
</template>

<script setup>
import StatusPill from './StatusPill.vue'

defineProps({
  rows: { type: Array, default: () => [] },
  nameLabel: { type: String, default: '对象' }
})
</script>

<style scoped>
.multi-line-cell {
  white-space: pre-line;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
</style>
