<template>
  <main class="login-page">
    <section class="login-card">
      <div class="login-card__brand">
        <span>Alert Forwarder</span>
        <h1>监控告警控制台</h1>
        <p>统一管理告警、巡检、监控套件与应用目录。</p>
      </div>

      <el-form class="login-form" label-position="top" @submit.prevent="submit">
        <el-form-item label="用户名">
          <el-input v-model="form.username" autocomplete="username" autofocus @keyup.enter="submit" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            show-password
            @keyup.enter="submit"
          />
        </el-form-item>
        <el-button class="login-form__submit" type="primary" :loading="submitting" @click="submit">
          登录控制台
        </el-button>
      </el-form>
    </section>
  </main>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { apiPost } from '../../../api/client'

const submitting = ref(false)
const form = reactive({
  username: '',
  password: ''
})

async function submit() {
  if (!form.username.trim() || !form.password) {
    ElMessage.warning('请输入用户名和密码')
    return
  }
  try {
    submitting.value = true
    const payload = await apiPost('/api/web/login', form)
    window.location.href = payload.redirect_url || '/ui/report'
  } catch (error) {
    ElMessage.error(error.message || '登录失败')
  } finally {
    submitting.value = false
  }
}
</script>
