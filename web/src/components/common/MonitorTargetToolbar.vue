<template>
  <div class="monitor-target-toolbar">
    <el-input
      v-model="query"
      class="monitor-target-toolbar__search"
      :aria-label="$t('common.searchMonitorTargets')"
      :placeholder="$t('common.searchMonitorTargets')"
      :disabled="disabled"
      clearable
    />
    <label class="monitor-size">
      {{ $t('common.monitorPageSize') }}
      <select v-model.number="pageSize" :disabled="disabled">
        <option v-for="size in monitorSizes" :key="size" :value="size">{{ size }}</option>
      </select>
    </label>
    <nav v-if="total > pageSize" :aria-label="$t('common.monitorTargetPages')">
      <el-pagination
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        :pager-count="5"
        :disabled="disabled"
        background
        layout="prev, pager, next"
      />
    </nav>
  </div>
</template>

<script setup lang="ts">
import { ElInput, ElPagination } from 'element-plus'
import { monitorSizes } from '@/composables/useMonitorTargetList'

const pageSize = defineModel<number>('pageSize', { required: true })
const query = defineModel<string>('query', { required: true })
const page = defineModel<number>('page', { required: true })
defineProps<{ total: number; disabled: boolean }>()
</script>

<style scoped lang="scss">
.monitor-target-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
}

.monitor-target-toolbar__search {
  flex: 1 1 180px;
  max-width: 320px;
}
.monitor-size {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--color-text-secondary);
}

.monitor-size select {
  background: var(--color-bg-secondary);
  color: var(--color-text-primary);
  border: 1px solid var(--color-border-light);
  padding: 6px 8px;
  border-radius: 6px;
}
</style>
