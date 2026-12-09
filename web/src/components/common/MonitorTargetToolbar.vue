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

const query = defineModel<string>('query', { required: true })
const page = defineModel<number>('page', { required: true })
defineProps<{ pageSize: number; total: number; disabled: boolean }>()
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
</style>
