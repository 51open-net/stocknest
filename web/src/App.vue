<script setup lang="ts">
import { onMounted } from 'vue'
import DashboardLayout from './layouts/DashboardLayout.vue'
import { restoreSession, sessionReady, user } from './stores/session'
import Login from './views/Login.vue'

onMounted(restoreSession)
</script>

<template>
  <DashboardLayout v-if="user" :user="user" />
  <Login v-else-if="sessionReady" />
</template>
