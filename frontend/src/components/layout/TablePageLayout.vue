<template>
  <div class="table-page-layout" :class="{ 'mobile-mode': isMobile }">
    <!-- 合并操作与筛选：两者同时存在时置于同一张毛玻璃工具栏卡片（左筛选 / 右操作） -->
    <div
      v-if="$slots.filters && $slots.actions"
      class="card layout-section-fixed relative z-20 flex flex-wrap items-center justify-between gap-3 px-4 py-3"
    >
      <div class="min-w-0 flex-1">
        <slot name="filters" />
      </div>
      <div class="flex shrink-0 flex-wrap items-center justify-end gap-2">
        <slot name="actions" />
      </div>
    </div>

    <!-- 固定区域：操作按钮（仅提供 actions 时） -->
    <div v-else-if="$slots.actions" class="layout-section-fixed relative z-20">
      <slot name="actions" />
    </div>

    <!-- 固定区域：搜索和过滤器（仅提供 filters 时） -->
    <div v-else-if="$slots.filters" class="layout-section-fixed relative z-20">
      <slot name="filters" />
    </div>

    <!-- 滚动区域：表格与一体式底部分页栏 -->
    <div class="layout-section-scrollable relative z-10">
      <div class="card table-scroll-container">
        <div class="table-scroll-body flex min-h-0 flex-1 flex-col">
          <slot name="table" />
        </div>

        <!-- 固定区域：分页器（集成在表格卡片底部，避免裸线悬空） -->
        <div v-if="$slots.pagination" class="layout-section-fixed">
          <slot name="pagination" />
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'

const isMobile = ref(false)

const checkMobile = () => {
  isMobile.value = window.innerWidth < 1024
}

onMounted(() => {
  checkMobile()
  window.addEventListener('resize', checkMobile)
})

onUnmounted(() => {
  window.removeEventListener('resize', checkMobile)
})
</script>

<style scoped>
/* 桌面端：Flexbox 布局 */
.table-page-layout {
  @apply flex flex-col gap-4;
  height: calc(100vh - 68px - 2.25rem); /* 减去 desktop floating header (12+56=68px) + main pt-4/pb-5 (36px) */
}

.layout-section-fixed {
  @apply flex-shrink-0;
}

.layout-section-scrollable {
  @apply flex-1 min-h-0 flex flex-col;
}

/* 表格滚动容器 - 增强版表体滚动方案，继承统一 Precision Glass .card tokens */
.table-scroll-container {
  @apply flex h-full flex-col overflow-hidden rounded-2xl;
}

.table-scroll-container :deep(.table-wrapper) {
  @apply flex-1 overflow-x-auto overflow-y-auto;
  /* 确保横向滚动条显示在最底部 */
  scrollbar-gutter: stable;
}

.table-scroll-container :deep(table) {
  @apply w-full;
  min-width: max-content; /* 关键：确保表格宽度根据内容撑开，从而触发横向滚动 */
  display: table; /* 使用标准 table 布局以支持 sticky 列 */
}

.table-scroll-container :deep(thead) {
  background-color: var(--v6-sticky-head-bg, #ECEFF9);
  backdrop-filter: none;
  -webkit-backdrop-filter: none;
}

.dark .table-scroll-container :deep(thead) {
  background-color: var(--v6-sticky-head-bg, #0B101D);
}

.table-scroll-container :deep(tbody) {
  /* 保持默认 table-row-group 显示，不使用 block */
}

.table-scroll-container :deep(th) {
  padding: var(--density-table-py, 0.5rem) var(--density-table-px, 0.75rem);
  @apply text-left text-xs font-semibold;
  color: var(--v6-tbl-head-ink, #0F172A);
  border-bottom: 1px solid var(--v6-tbl-head-line, rgba(15, 23, 42, 0.09));
}

.table-scroll-container :deep(td) {
  @apply text-sm;
  color: var(--v6-ink, #0B1220);
  border-bottom: 1px solid var(--v6-tbl-row-line, rgba(15, 23, 42, 0.06));
}

.table-scroll-container :deep(td:not(.table-empty-cell)) {
  padding: var(--density-table-py, 0.5rem) var(--density-table-px, 0.75rem);
}

/* 移动端：恢复正常滚动 */
.table-page-layout.mobile-mode {
  /* 卡片随文档滚动时，父布局也必须随内容增高，避免提前结束顶栏的 sticky 范围。 */
  height: auto;
}

.table-page-layout.mobile-mode .table-scroll-container {
  @apply h-auto overflow-visible border-none shadow-none bg-transparent;
}

.table-page-layout.mobile-mode .layout-section-scrollable {
  @apply flex-none min-h-fit;
}

.table-page-layout.mobile-mode .table-scroll-body {
  @apply flex-none min-h-fit;
}

.table-page-layout.mobile-mode .table-scroll-container :deep(table) {
  @apply flex-none;
  display: table;
  min-width: 100%;
}
</style>
