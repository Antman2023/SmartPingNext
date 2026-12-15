<template>
  <div class="monitor-target-toolbar">
    <el-input
      v-model="query"
      class="monitor-target-toolbar__search"
      :aria-label="$t('common.searchMonitorTargets')"
      :placeholder="$t(narrow ? 'common.searchNodesShort' : 'common.searchMonitorTargets')"
      :disabled="disabled"
      clearable
    />
    <label class="monitor-size">
      <span :class="{ 'sr-only': narrow }">{{ $t('common.monitorPageSize') }}</span>
      <select v-model.number="pageSize" :disabled="disabled">
        <option v-for="size in monitorSizes" :key="size" :value="size">
          {{ size === autoSize ? $t('common.autoPageSize') : size < 0 ? $t('common.allTargets') : size }}
        </option>
      </select>
    </label>
    <label class="monitor-size">
      <input v-model="compact" type="checkbox" />
      {{ $t('common.compactView') }}
    </label>
    <nav v-if="effectiveSize > 0 && total > effectiveSize" :aria-label="$t('common.monitorTargetPages')">
      <el-pagination
        v-model:current-page="page"
        :page-size="effectiveSize"
        :total="total"
        :pager-count="5"
        :disabled="disabled"
        background
        :layout="narrow ? 'prev, slot, next' : 'prev, pager, next'"
      >
        <span>{{ page }} / {{ Math.ceil(total / effectiveSize) }}</span>
      </el-pagination>
    </nav>
  </div>
</template>

<script setup lang="ts">
import { ElInput, ElPagination } from 'element-plus'
import { useViewportCompact } from '@/composables/useViewportCompact'
import { autoSize, monitorSizes } from '@/composables/useMonitorTargetList'

const { isCompact: narrow } = useViewportCompact(640)
const compact = defineModel<boolean>('compact', { required: true })
const pageSize = defineModel<number>('pageSize', { required: true })
const query = defineModel<string>('query', { required: true })
const page = defineModel<number>('page', { required: true })
defineProps<{ total: number; effectiveSize: number; disabled: boolean }>()
</script>

<style scoped lang="scss">
.monitor-target-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 10px;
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

@media (max-width: 640px) {
  .monitor-target-toolbar {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: 6px;
  }
  .monitor-target-toolbar__search {
    min-width: 0;
    max-width: none;
    :deep(.el-input__wrapper) { padding-inline: 6px; }
  }
  .monitor-size {
    gap: 4px;
    min-height: 36px;
    white-space: nowrap;
  }
  .monitor-size select {
    padding-inline: 3px;
    min-height: 34px;
  }
  nav {
    grid-column: 1 / -1;
    justify-self: center;
  }
}
</style>
