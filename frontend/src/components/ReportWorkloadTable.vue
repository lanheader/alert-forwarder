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
    <el-table-column label="CPU" align="center">
      <el-table-column prop="CPUUsageValue" label="实际使用" width="120" align="right" sortable :sort-method="cpuUsageSort">
        <template #default="{ row }">{{ row.CPUUsage }}</template>
      </el-table-column>
      <el-table-column prop="CPURequestValue" label="请求" width="105" align="right" sortable :sort-method="cpuRequestSort">
        <template #default="{ row }">{{ row.CPURequest }}</template>
      </el-table-column>
      <el-table-column prop="CPULimitValue" label="限制" width="105" align="right" sortable :sort-method="cpuLimitSort">
        <template #default="{ row }">{{ row.CPULimit }}</template>
      </el-table-column>
      <el-table-column prop="CPURequestRatioValue" label="使用/请求" width="125" align="right" sortable :sort-method="cpuRequestRatioSort">
        <template #default="{ row }">{{ row.CPURequestRatio }}</template>
      </el-table-column>
      <el-table-column prop="CPULimitRatioValue" label="使用/限制" width="125" align="right" sortable :sort-method="cpuLimitRatioSort">
        <template #default="{ row }">{{ row.CPULimitRatio }}</template>
      </el-table-column>
    </el-table-column>
    <el-table-column label="内存" align="center">
      <el-table-column prop="MemoryUsageValue" label="实际使用" width="125" align="right" sortable :sort-method="memoryUsageSort">
        <template #default="{ row }">{{ row.MemoryUsage }}</template>
      </el-table-column>
      <el-table-column prop="MemoryRequestValue" label="请求" width="115" align="right" sortable :sort-method="memoryRequestSort">
        <template #default="{ row }">{{ row.MemoryRequest }}</template>
      </el-table-column>
      <el-table-column prop="MemoryLimitValue" label="限制" width="115" align="right" sortable :sort-method="memoryLimitSort">
        <template #default="{ row }">{{ row.MemoryLimit }}</template>
      </el-table-column>
      <el-table-column prop="MemoryRequestRatioValue" label="使用/请求" width="125" align="right" sortable :sort-method="memoryRequestRatioSort">
        <template #default="{ row }">{{ row.MemoryRequestRatio }}</template>
      </el-table-column>
      <el-table-column prop="MemoryLimitRatioValue" label="使用/限制" width="125" align="right" sortable :sort-method="memoryLimitRatioSort">
        <template #default="{ row }">{{ row.MemoryLimitRatio }}</template>
      </el-table-column>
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

const compareNullableNumber = (key) => (left, right) => {
  const leftValue = left[key]
  const rightValue = right[key]
  if (leftValue == null && rightValue == null) return 0
  if (leftValue == null) return -1
  if (rightValue == null) return 1
  return leftValue - rightValue
}

const cpuUsageSort = compareNullableNumber('CPUUsageValue')
const cpuRequestSort = compareNullableNumber('CPURequestValue')
const cpuLimitSort = compareNullableNumber('CPULimitValue')
const cpuRequestRatioSort = compareNullableNumber('CPURequestRatioValue')
const cpuLimitRatioSort = compareNullableNumber('CPULimitRatioValue')
const memoryUsageSort = compareNullableNumber('MemoryUsageValue')
const memoryRequestSort = compareNullableNumber('MemoryRequestValue')
const memoryLimitSort = compareNullableNumber('MemoryLimitValue')
const memoryRequestRatioSort = compareNullableNumber('MemoryRequestRatioValue')
const memoryLimitRatioSort = compareNullableNumber('MemoryLimitRatioValue')
</script>

<style scoped>
.multi-line-cell {
  white-space: pre-line;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
</style>
