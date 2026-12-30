<script setup lang="ts">
import { ref } from 'vue'
import { ArrowUpRight } from '@lucide/vue'
import { login } from '../stores/session'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage } from '../stores/messages'

const username = ref('')
const password = ref('')
const loginError = ref('')
const loading = ref(false)

async function submit() {
  if (!username.value.trim() || !password.value) {
    loginError.value = '请输入用户名和密码'
    return
  }
  loading.value = true
  loginError.value = ''
  try {
    await login(username.value.trim(), password.value)
  } catch (error) {
    loginError.value = errorMessage(error, '无法连接登录服务，请稍后重试')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <main class="login-shell">
    <section class="login-card">
      <div class="brand-mark">SN</div>
      <h1>StockNest</h1>
      <p>股票行情数据服务</p>
      <form novalidate @submit.prevent="submit">
        <label for="username">用户名<input id="username" v-model="username" autocomplete="username" required placeholder="输入用户名" /></label>
        <label for="password">密码<input id="password" v-model="password" type="password" autocomplete="current-password" required placeholder="输入密码" /></label>
        <AppMessage v-if="loginError" type="error">{{ loginError }}</AppMessage>
        <button class="primary-button login-button" :disabled="loading">
          {{ loading ? '登录中...' : '登录行情后台' }} <ArrowUpRight :size="16" />
        </button>
      </form>
    </section>
  </main>
</template>

<style scoped>
h1, .brand-mark { letter-spacing: 0; }
</style>
