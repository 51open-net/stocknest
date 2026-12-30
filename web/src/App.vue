<script setup lang="ts">
import { onMounted } from 'vue'
import AppMessage from './components/AppMessage.vue'
import { dismiss, notices } from './stores/messages'
import DashboardLayout from './layouts/DashboardLayout.vue'
import { restoreSession, sessionReady, user } from './stores/session'
import Login from './views/Login.vue'

onMounted(restoreSession)
</script>

<template>
  <DashboardLayout v-if="user" :user="user" />
  <Login v-else-if="sessionReady" />
  <div class="message-stack">
    <AppMessage v-for="item in notices" :key="item.id" :type="item.type" floating @close="dismiss(item.id)">
      {{ item.text }}
    </AppMessage>
  </div>
</template>

<style scoped>
.message-stack {
  position: fixed;
  z-index: 100;
  top: max(12px, env(safe-area-inset-top));
  inset-inline: 12px;
  margin: auto;
  max-width: 460px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  pointer-events: none;
}
</style>
