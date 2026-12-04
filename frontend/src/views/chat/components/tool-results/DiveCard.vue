<template>
  <div class="dive-card" data-testid="dive-card">
    <div class="dive-card__header">
      <span class="dive-card__badge">{{ $t('dataDive.badge') }}</span>
      <span class="dive-card__title" :title="data.title">{{ data.title }}</span>
      <t-tag size="small" variant="outline">v{{ data.version }}</t-tag>
    </div>
    <p class="dive-card__meta">
      {{ $t('dataDive.cardCount', { n: data.card_count }) }}
    </p>
    <p class="dive-card__hint">{{ $t('dataDive.openHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import type { DiveCardData } from '@/types/tool-results'

defineProps<{ data: DiveCardData }>()
</script>

<style scoped lang="less">
.dive-card {
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
  padding: 12px 14px;
  background: var(--td-bg-color-container);
}

.dive-card__header {
  display: flex;
  align-items: center;
  gap: 8px;
}

.dive-card__badge {
  font-size: var(--app-text-xs);
  color: var(--td-brand-color);
  border: 1px solid var(--td-brand-color);
  border-radius: 4px;
  padding: 1px 6px;
  white-space: nowrap;
}

.dive-card__title {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.dive-card__meta {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  margin: 8px 0 4px;
}

.dive-card__hint {
  color: var(--td-text-color-placeholder);
  font-size: var(--app-text-sm);
  margin: 0;
}
</style>
