<script setup lang="ts">
import { ArrowDown, ArrowDownUp, ArrowUp } from '@lucide/vue'

type SortDirection = 'asc' | 'desc'

const props = defineProps<{
  columns: readonly string[]
  align?: 'left' | 'right'
  sortableColumns?: readonly string[]
  sortColumn?: string
  sortDirection?: SortDirection
}>()

const emit = defineEmits<{ sort: [column: string] }>()

function isSortable(column: string) {
  return props.sortableColumns?.includes(column) ?? false
}

function sortIcon(column: string) {
  if (props.sortColumn !== column) return ArrowDownUp
  return props.sortDirection === 'asc' ? ArrowUp : ArrowDown
}

function ariaSort(column: string) {
  if (props.sortColumn !== column) return isSortable(column) ? 'none' : undefined
  return props.sortDirection === 'asc' ? 'ascending' : 'descending'
}
</script>

<template>
  <div class="data-table panel">
    <table :style="{ textAlign: align ?? 'left' }">
      <thead>
        <tr>
          <th v-for="column in columns" :key="column" scope="col" :aria-sort="ariaSort(column)">
            <button v-if="isSortable(column)" type="button" class="sort-button" :aria-label="'按' + column + '排序'" @click="emit('sort', column)">
              <slot name="header" :column="column">{{ column }}</slot>
              <component :is="sortIcon(column)" :size="13" aria-hidden="true" />
            </button>
            <slot v-else name="header" :column="column">{{ column }}</slot>
          </th>
        </tr>
      </thead>
      <tbody><slot /></tbody>
    </table>
  </div>
</template>

<style scoped>
.data-table { min-width: 0; overflow-x: auto; padding: 0; }
table { width: 100%; border-collapse: separate; border-spacing: 0; white-space: nowrap; font-size: 13px; font-variant-numeric: tabular-nums; }
table :deep(tr) { background: var(--panel); }
table :deep(th), table :deep(td) { padding: 13px 10px; border-bottom: 1px solid var(--line); }
table :deep(tr > :first-child) { position: sticky; left: 0; background: inherit; text-align: left; padding-left: 16px; }
table :deep(tr > :last-child) { padding-right: 16px; }
table :deep(thead th) {
  text-align: inherit;
  color: #2c5d50;
  background: #e6f0eb;
  font-size: 12px;
  font-weight: 650;
}
table :deep(thead tr > :first-child) { background: #e6f0eb; }
table :deep(.sort-button) {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  padding: 0;
  border: 0;
  color: inherit;
  background: transparent;
  font: inherit;
  text-align: inherit;
}
table :deep(.sort-button:hover) { color: var(--ink); }
table :deep(.sort-button:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
table :deep(.sort-button svg) { flex: none; opacity: .72; }
tbody :deep(th) { white-space: normal; min-width: 95px; max-width: 155px; overflow-wrap: anywhere; }
tbody :deep(small) { display: block; margin-top: 4px; font-size: 11px; font-weight: 500; color: var(--muted); }
tbody :deep(tr:last-child > *) { border-bottom: 0; }
@media (hover: hover) {
  tbody :deep(tr:hover) { background-color: #fff3df; }
}
@media (max-width: 560px) {
  table :deep(th), table :deep(td) { padding-inline: 6px; }
  table :deep(tr > :first-child) { padding-left: 8px; }
  table :deep(tr > :last-child) { padding-right: 8px; }
}
</style>
