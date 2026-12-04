<template>
  <main class="dives-page">
    <header class="dives-page__header">
      <div class="dives-page__title-row">
        <h2>{{ t('dataDive.title') }}</h2>
        <div class="dives-page__tools">
          <t-button variant="outline" size="small" :loading="loading" @click="reload">
            {{ t('dataConnections.refresh') }}
          </t-button>
        </div>
      </div>
      <p class="dives-page__subtitle">{{ t('dataDive.description') }}</p>
    </header>

    <div v-if="loading" class="loading-container">
      <t-loading :text="t('common.loading')" />
    </div>

    <section v-else class="dives-page__main">
      <div v-if="items.length === 0" class="empty-state">
        <t-empty :description="t('dataDive.empty')" />
        <p class="empty-hint">{{ t('dataDive.emptyHint') }}</p>
      </div>
      <t-table v-else row-key="id" :data="items" :columns="columns" size="small" table-layout="auto">
        <template #title="{ row }">
          <a @click.prevent="openDive(row)">{{ row.title }}</a>
        </template>
        <template #version="{ row }">
          v{{ row.version }}
        </template>
        <template #updated_at="{ row }">
          {{ formatTime(row.updated_at) }}
        </template>
        <template #op="{ row }">
          <t-space size="small">
            <t-button variant="text" size="small" @click="openDive(row)">{{ t('dataDive.open') }}</t-button>
            <t-popconfirm :content="t('dataDive.deleteConfirm', { name: row.title })"
              :confirm-btn="{ content: t('common.delete'), theme: 'danger' }" :cancel-btn="t('common.cancel')"
              @confirm="remove(row)">
              <t-button variant="text" size="small" theme="danger">{{ t('common.delete') }}</t-button>
            </t-popconfirm>
          </t-space>
        </template>
      </t-table>
    </section>

    <t-dialog v-model:visible="viewerOpen" :header="viewerTitle" width="90%" :footer="false" @close="closeViewer">
      <iframe v-if="viewerUrl" :src="viewerUrl" class="dive-viewer" sandbox="allow-scripts" :title="viewerTitle" />
      <div v-else class="loading-container">
        <t-loading :text="t('common.loading')" size="small" />
      </div>
    </t-dialog>
  </main>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import { deleteDive, listDives, openDiveBundle, type DivePreview } from '@/api/data-dives'

const { t } = useI18n()

const items = ref<DivePreview[]>([])
const loading = ref(true)
const viewerOpen = ref(false)
const viewerTitle = ref('')
const viewerUrl = ref('')

const columns = computed(() => [
  { colKey: 'title', title: t('dataDive.name') },
  { colKey: 'version', title: t('dataDive.version'), width: 100 },
  { colKey: 'card_count', title: t('dataDive.cards'), width: 100 },
  { colKey: 'updated_at', title: t('dataDive.updatedAt'), width: 200 },
  { colKey: 'op', title: t('dataDive.actions'), width: 200 },
])

function formatTime(v: string) {
  try {
    return new Date(v).toLocaleString()
  } catch {
    return v
  }
}

async function reload() {
  loading.value = true
  try {
    const res = await listDives()
    items.value = res.data ?? []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataDive.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function openDive(row: DivePreview) {
  viewerTitle.value = `${row.title} · v${row.version}`
  viewerUrl.value = ''
  viewerOpen.value = true
  try {
    viewerUrl.value = await openDiveBundle(row.id)
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataDive.bundleFailed'))
    viewerOpen.value = false
  }
}

function closeViewer() {
  viewerOpen.value = false
  if (viewerUrl.value) {
    URL.revokeObjectURL(viewerUrl.value)
    viewerUrl.value = ''
  }
}

async function remove(row: DivePreview) {
  try {
    await deleteDive(row.id)
    await reload()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataDive.deleteFailed'))
  }
}

onMounted(reload)
onBeforeUnmount(closeViewer)
</script>

<style scoped lang="less">
.dives-page {
  padding: 20px 24px;
  max-width: 1200px;
}

.dives-page__title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.dives-page__title-row h2 {
  margin: 0;
  font-size: 20px;
}

.dives-page__subtitle {
  color: var(--td-text-color-secondary);
  margin: 8px 0 16px;
}

.loading-container {
  padding: 48px 0;
  text-align: center;
}

.empty-state {
  text-align: center;
  padding: 12px 0;
}

.empty-hint {
  color: var(--td-text-color-secondary);
  margin: 8px 0 0;
}

.dive-viewer {
  width: 100%;
  height: 70vh;
  border: 1px solid var(--td-component-stroke);
  border-radius: var(--app-radius-sm);
  background: #fff;
}
</style>
