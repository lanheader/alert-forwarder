<template>
  <router-view v-if="isPublicPage" />

  <div v-else class="console-shell">
    <aside class="console-sidebar">
      <div class="console-brand">
        <small>Alert Forwarder</small>
        <strong>监控告警控制台</strong>
      </div>

      <el-menu
        :default-active="activeMenu"
        class="console-menu"
        router
        background-color="transparent"
        text-color="rgba(230, 236, 246, 0.72)"
        active-text-color="#ffffff"
      >
        <el-menu-item index="/report">巡检报告</el-menu-item>
		<el-menu-item index="/app-store">应用商店</el-menu-item>
		<el-sub-menu index="monitoring-config">
		  <template #title>监控配置</template>
		  <el-menu-item index="/monitoring/jobs">采集任务</el-menu-item>
		  <el-menu-item index="/monitoring/rules">告警规则</el-menu-item>
		  <el-menu-item index="/monitoring/alertmanager">聚合路由</el-menu-item>
		</el-sub-menu>
        <el-menu-item index="/history">告警历史</el-menu-item>
		<el-menu-item index="/template">告警配置</el-menu-item>
        <el-menu-item index="/receivers">接收器管理</el-menu-item>
        <el-menu-item index="/settings">基础设置</el-menu-item>
      </el-menu>
    </aside>

    <div class="console-main">
      <header class="console-topbar">
        <div class="console-topbar__left"></div>

        <div class="console-topbar__center">
          <h1>{{ pageMeta.title }}</h1>
          <p>{{ pageMeta.description }}</p>
        </div>

        <div class="console-topbar__right">
          <div class="console-user">
            <strong>{{ session.username || '管理员' }}</strong>
            <span>当前会话在线</span>
          </div>
          <el-button :loading="loggingOut" plain @click="logout">退出登录</el-button>
        </div>
      </header>

      <main class="console-content">
        <router-view v-if="session.ready" />
        <div v-else class="console-loading">
          <el-skeleton :rows="8" animated />
        </div>
      </main>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, provide, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { apiGet, apiPost } from './api/client'

const route = useRoute()
const isPublicPage = computed(() => route.meta?.public === true)
const loggingOut = ref(false)
const session = reactive({
  ready: false,
  username: '',
  csrfToken: ''
})

provide('sessionState', session)

const pageMeta = computed(() => ({
  title: route.meta?.title || 'Alert Forwarder',
  description: route.meta?.description || ''
}))

const activeMenu = computed(() => {
  const fullPath = route.path
  if (fullPath.startsWith('/history')) {
    return '/history'
  }
  if (fullPath === '/app-store') {
	return '/app-store'
  }
  if (fullPath.startsWith('/monitoring/')) {
    return fullPath
  }
  if (fullPath.startsWith('/template')) {
    return '/template'
  }
  if (fullPath.startsWith('/receivers')) {
    return '/receivers'
  }
  if (fullPath.startsWith('/settings') || fullPath.startsWith('/test')) {
    return '/settings'
  }
  return '/report'
})

async function loadSession() {
  const payload = await apiGet('/api/web/session')
  session.username = payload.username || ''
  session.csrfToken = payload.csrf_token || ''
  session.ready = true
}

async function logout() {
  try {
    loggingOut.value = true
    await apiPost('/api/web/logout', {})
    window.location.href = '/login'
  } catch (error) {
    ElMessage.error(error.message || '退出登录失败')
  } finally {
    loggingOut.value = false
  }
}

onMounted(async () => {
  if (isPublicPage.value) {
    return
  }
  try {
    await loadSession()
  } catch (error) {
    ElMessage.error(error.message || '会话初始化失败')
  }
})
</script>
