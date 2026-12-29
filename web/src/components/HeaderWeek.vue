<script setup lang="ts">
import { useWeekLabel } from '../composables/useWeekLabel'

const label = useWeekLabel()
</script>

<template>
  <div class="eyebrow">{{ label }}</div>
</template>

<style scoped>
.eyebrow { letter-spacing: 0; }
</style>
