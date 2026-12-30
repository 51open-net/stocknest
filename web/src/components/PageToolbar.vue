<script setup lang="ts">
defineProps<{
  title: string
  count?: string | number
}>()
</script>

<template>
  <div class="page-toolbar">
    <h2>{{ title }}<small v-if="count !== undefined">{{ count }}</small></h2>
    <div class="actions"><slot /></div>
  </div>
</template>

<style scoped>
.page-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 16px;
}
h2 { font-size: 16px; }
h2 small { margin-left: 6px; color: var(--muted); font-size: 12px; font-weight: 500; }
.actions { display: flex; align-items: center; gap: 10px; }
</style>
