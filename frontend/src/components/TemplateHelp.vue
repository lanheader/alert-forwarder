<template>
  <div class="template-help" role="note">
    <div class="template-help__head">
      <div>
        <strong>模板语法</strong>
        <span>标题使用纯文本；正文使用 Jinja2 风格模板，渲染后按飞书卡片 Markdown 发送。</span>
      </div>
      <el-tag size="small" effect="plain" type="info">Jinja2 风格</el-tag>
    </div>

    <el-collapse v-model="activeSections" class="template-help__collapse">
      <el-collapse-item title="常用变量" name="variables">
        <el-table :data="variableRows" size="small" table-layout="fixed">
          <el-table-column label="变量" min-width="300">
            <template #default="scope">
              <code class="template-help__code">{{ scope.row.Expression }}</code>
            </template>
          </el-table-column>
          <el-table-column prop="Description" label="含义" min-width="220" />
        </el-table>
      </el-collapse-item>

      <el-collapse-item title="循环与条件" name="controls">
        <el-table :data="controlRows" size="small" table-layout="fixed">
          <el-table-column label="写法" min-width="360">
            <template #default="scope">
              <code class="template-help__code">{{ scope.row.Expression }}</code>
            </template>
          </el-table-column>
          <el-table-column prop="Description" label="用途" min-width="220" />
        </el-table>
        <el-alert
          v-if="legacyNotice"
          class="template-help__legacy"
          type="warning"
          :closable="false"
          :title="`${legacyNotice.Expression}：${legacyNotice.Description}`"
        />
      </el-collapse-item>

      <el-collapse-item title="Markdown 与卡片样式" name="markdown">
        <div class="template-help__syntax-grid">
          <div><code>**文本**</code><span>粗体</span></div>
          <div><code>*文本*</code><span>斜体</span></div>
          <div><code>- 内容</code><span>列表</span></div>
          <div><code>`内容`</code><span>行内代码</span></div>
          <div><code>[名称](链接)</code><span>链接</span></div>
          <div><code># 标题</code><span>转换为加粗标题</span></div>
          <div><code>---</code><span>转换为卡片分隔线</span></div>
        </div>
        <p class="template-help__note">复杂表格和 HTML 不保证在飞书中正确显示。</p>
      </el-collapse-item>
    </el-collapse>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue'

const props = defineProps({
  examples: {
    type: Array,
    default: () => []
  }
})

const activeSections = ref([])
const variableRows = computed(() => props.examples.filter((item) => item.Category === 'variable'))
const controlRows = computed(() => props.examples.filter((item) => item.Category === 'control'))
const legacyNotice = computed(() => props.examples.find((item) => item.Category === 'legacy'))
</script>
