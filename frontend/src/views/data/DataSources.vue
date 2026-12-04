<template>
  <main class="data-sources-page">
    <header class="data-sources-page__header">
      <div class="data-sources-page__title-row">
        <h2>{{ t('dataConnections.title') }}</h2>
        <div class="data-sources-page__tools">
          <t-button variant="outline" size="small" :loading="loading" @click="reload">
            {{ t('dataConnections.refresh') }}
          </t-button>
          <t-button theme="primary" size="small" @click="startCreate">
            <template #icon><t-icon name="add" size="16px" /></template>
            {{ t('dataConnections.add') }}
          </t-button>
        </div>
      </div>
      <p class="data-sources-page__subtitle">{{ t('dataConnections.description') }}</p>
    </header>

    <div v-if="loading" class="loading-container">
      <t-loading :text="t('common.loading')" />
    </div>

    <section v-else class="data-sources-page__main">
      <div v-if="items.length === 0" class="empty-state">
        <t-empty :description="t('dataConnections.empty')" />
        <p class="empty-hint">{{ t('dataConnections.emptyHint') }}</p>
      </div>
      <t-table v-else row-key="id" :data="items" :columns="columns" size="small" table-layout="auto">
        <template #status="{ row }">
          <t-tag :theme="row.status === 'error' ? 'danger' : 'success'" size="small">
            {{ row.status === 'error' ? t('dataConnections.error') : t('dataConnections.active') }}
          </t-tag>
        </template>
        <template #lastTested="{ row }">
          {{ row.last_tested_at ? formatTime(row.last_tested_at) : t('dataConnections.neverTested') }}
        </template>
        <template #op="{ row }">
          <t-space size="small">
            <t-button variant="text" size="small" @click="browse(row)">{{ t('dataConnections.schemaTitle') }}</t-button>
            <t-button variant="text" size="small" @click="edit(row)">{{ t('dataConnections.edit') }}</t-button>
            <t-popconfirm :content="t('dataConnections.deleteConfirm', { name: row.name || t('dataConnections.unnamed') })"
              :confirm-btn="{ content: t('common.delete'), theme: 'danger' }" :cancel-btn="t('common.cancel')"
              @confirm="remove(row)">
              <t-button variant="text" size="small" theme="danger">{{ t('dataConnections.delete') }}</t-button>
            </t-popconfirm>
          </t-space>
        </template>
      </t-table>

      <section class="schema-panel">
        <h3>{{ t('dataConnections.schemaTitle') }}</h3>
        <p v-if="items.length === 0" class="schema-panel__hint">{{ t('dataConnections.schemaHint') }}</p>
        <div v-else class="schema-panel__controls">
          <t-select v-model="browseId" :options="browseOptions" :placeholder="t('dataConnections.schemaHint')"
            size="small" style="width: 280px" @change="loadTree" />
          <t-select v-if="databases.length > 0" v-model="browseDb" :options="databases"
            size="small" style="width: 220px" @change="onDatabaseChange" />
          <t-select v-if="schemas.length > 0" v-model="browseSchema" :options="schemas"
            size="small" style="width: 220px" @change="loadTables" />
          <t-select v-if="tables.length > 0" v-model="browseTable" :options="tables"
            :placeholder="t('dataConnections.table')" size="small" style="width: 240px" @change="loadPreview" />
          <t-input-number v-model="previewLimit" :min="1" :max="200" :label="t('dataConnections.limit')" size="small" style="width: 140px" />
          <t-button size="small" :disabled="!browseTable" :loading="previewLoading" @click="loadPreview">
            {{ t('dataConnections.load') }}
          </t-button>
        </div>
        <t-loading v-if="previewLoading" :text="t('common.loading')" size="small" />
        <div v-else-if="preview" class="schema-panel__preview">
          <h4>{{ t('dataConnections.previewTitle') }}</h4>
          <p class="schema-panel__meta">
            {{ preview.columns.length }} {{ t('dataConnections.columns') }} ·
            {{ preview.row_count }} {{ t('dataConnections.rows') }}
            <span v-if="preview.truncated">· {{ t('dataConnections.truncated') }}</span>
          </p>
          <t-table row-key="__row" :data="previewRows" :columns="previewColumns" size="small"
            table-layout="auto" max-height="420" />
          <t-empty v-if="preview.row_count === 0" :description="t('dataConnections.noPreview')" />
        </div>
      </section>
    </section>

    <t-dialog v-model:visible="dialogVisible" :header="editing ? t('dataConnections.editTitle') : t('dataConnections.createTitle')"
      width="560px" :confirm-btn="t('dataConnections.save')" :cancel-btn="t('dataConnections.cancel')"
      :confirm-loading="saving" @confirm="save" @cancel="closeDialog">
      <t-form label-width="120px" label-align="left">
        <t-form-item :label="t('dataConnections.name')">
          <t-input v-model="form.name" :placeholder="t('dataConnections.namePlaceholder')" />
        </t-form-item>
        <t-form-item :label="t('dataConnections.dbType')">
          <t-select v-model="form.db_type" :options="typeOptions" :placeholder="t('dataConnections.typePlaceholder')"
            :disabled="!!editing" @change="onTypeChange" />
        </t-form-item>
        <template v-if="activeParams.length > 0">
          <p class="dialog-section-title">{{ t('dataConnections.configTitle') }}</p>
          <t-form-item v-for="p in activeParams" :key="p.name" :label="p.label">
            <t-input v-model="form.config[p.name]" :type="isSecretParam(p) ? 'password' : 'text'"
              :placeholder="String(p.default ?? '')" />
          </t-form-item>
        </template>
        <t-space>
          <t-button variant="outline" size="small" :loading="testing" @click="testForm">
            {{ testing ? t('dataConnections.testing') : t('dataConnections.test') }}
          </t-button>
          <span v-if="testResult" :class="testResult.ok ? 'test-ok' : 'test-fail'">
            {{ testResult.ok ? t('dataConnections.testOk') : `${t('dataConnections.testFailed')}: ${testResult.error}` }}
          </span>
        </t-space>
      </t-form>
    </t-dialog>
  </main>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessagePlugin } from 'tdesign-vue-next'
import {
  createDataConnection,
  deleteDataConnection,
  getConnectionTree,
  listConnectionTables,
  listConnectorTypes,
  listDataConnections,
  previewConnectionTable,
  testDataConnection,
  updateDataConnection,
  type ConnectorType,
  type DataConnection,
} from '@/api/data-connections'

const { t } = useI18n()

const items = ref<DataConnection[]>([])
const loading = ref(true)
const connectorTypes = ref<ConnectorType[]>([])

const dialogVisible = ref(false)
const editing = ref<DataConnection | null>(null)
const saving = ref(false)
const testing = ref(false)
const testResult = ref<{ ok: boolean; error?: string } | null>(null)
const form = ref<{ name: string; db_type: string; config: Record<string, string> }>({
  name: '',
  db_type: '',
  config: {},
})

const browseId = ref('')
const databases = ref<Array<{ label: string; value: string }>>([])
const browseDb = ref('')
const schemas = ref<Array<{ label: string; value: string }>>([])
const browseSchema = ref('')
const tables = ref<Array<{ label: string; value: string }>>([])
const browseTable = ref('')
const previewLimit = ref(10)
const previewLoading = ref(false)
const preview = ref<null | {
  columns: string[]
  column_types: string[]
  rows: Array<Record<string, unknown>>
  row_count: number
  truncated?: boolean
}>(null)

const columns = computed(() => [
  { colKey: 'name', title: t('dataConnections.name') },
  { colKey: 'db_type', title: t('dataConnections.dbType'), width: 140 },
  { colKey: 'status', title: t('dataConnections.status'), width: 100 },
  { colKey: 'lastTested', title: t('dataConnections.lastTested'), width: 180 },
  { colKey: 'op', title: t('dataConnections.actions'), width: 240 },
])

const browseOptions = computed(() =>
  items.value.map((c) => ({ label: `${c.name} (${c.db_type})`, value: c.id })),
)

const typeOptions = computed(() =>
  connectorTypes.value.map((ct) => ({ label: `${ct.label} (${ct.name})`, value: ct.name })),
)

const activeParams = computed(() => {
  const ct = connectorTypes.value.find((x) => x.name === form.value.db_type)
  return ct ? ct.parameters : []
})

function isSecretParam(p: { tags?: string[]; name: string }) {
  if (p.tags && p.tags.includes('privacy')) return true
  return /pass|secret|token/i.test(p.name)
}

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
    const res = await listDataConnections()
    items.value = res.data ?? []
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.loadFailed'))
  } finally {
    loading.value = false
  }
}

async function loadTypes() {
  try {
    const res = await listConnectorTypes()
    connectorTypes.value = res.data ?? []
  } catch {
    connectorTypes.value = []
  }
}

function startCreate() {
  editing.value = null
  form.value = { name: '', db_type: '', config: {} }
  testResult.value = null
  dialogVisible.value = true
}

function edit(row: DataConnection) {
  editing.value = row
  // Secrets are never returned: start from blanks so empty input keeps them.
  form.value = { name: row.name, db_type: row.db_type, config: {} }
  testResult.value = null
  dialogVisible.value = true
}

function closeDialog() {
  dialogVisible.value = false
}

function onTypeChange() {
  form.value.config = {}
  testResult.value = null
}

async function testForm() {
  testing.value = true
  testResult.value = null
  try {
    await testDataConnection({ db_type: form.value.db_type, config: form.value.config })
    testResult.value = { ok: true }
  } catch (e: any) {
    testResult.value = { ok: false, error: e?.message || t('dataConnections.testRequestFailed') }
  } finally {
    testing.value = false
  }
}

async function save() {
  saving.value = true
  try {
    if (editing.value) {
      await updateDataConnection(editing.value.id, { name: form.value.name, config: form.value.config })
    } else {
      await createDataConnection({ name: form.value.name, db_type: form.value.db_type, config: form.value.config })
    }
    dialogVisible.value = false
    await reload()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.saveFailed'))
  } finally {
    saving.value = false
  }
}

async function remove(row: DataConnection) {
  try {
    await deleteDataConnection(row.id)
    await reload()
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.deleteFailed'))
  }
}

function treeDatabases(tree: Record<string, unknown>): Array<{ label: string; value: string; has_schemas?: boolean }> {
  const dbs = (tree.databases ?? []) as Array<{ name?: string; has_schemas?: boolean }>
  return dbs
    .filter((d) => typeof d?.name === 'string')
    .map((d) => ({ label: d.name as string, value: d.name as string, has_schemas: d.has_schemas }))
}

async function browse(row: DataConnection) {
  browseId.value = row.id
  browseDb.value = ''
  browseSchema.value = ''
  browseTable.value = ''
  preview.value = null
  await loadTree()
  document.querySelector('.schema-panel')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}

async function loadTree() {
  databases.value = []
  schemas.value = []
  tables.value = []
  preview.value = null
  if (!browseId.value) return
  try {
    const res = await getConnectionTree(browseId.value)
    databases.value = treeDatabases((res.data ?? {}) as Record<string, unknown>)
    // Dialects without catalogs (sqlite/duckdb/clickhouse single-db): load tables directly.
    if (databases.value.length === 0) {
      await loadTables()
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.schemaFailed'))
  }
}

async function onDatabaseChange() {
  browseSchema.value = ''
  browseTable.value = ''
  preview.value = null
  // PostgreSQL-style dialects carry schemas; other engines list tables for
  // the database directly. Either way the tables call resolves it.
  schemas.value = []
  await loadTables()
}

async function loadTables() {
  tables.value = []
  browseTable.value = ''
  preview.value = null
  if (!browseId.value) return
  try {
    const res = await listConnectionTables(browseId.value, {
      database: browseDb.value || undefined,
      schema: browseSchema.value || undefined,
    })
    tables.value = (res.data ?? [])
      .filter((tb) => typeof tb?.name === 'string')
      .map((tb) => ({ label: `${tb.name as string}${tb.type ? ` (${tb.type})` : ''}`, value: tb.name as string }))
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.schemaFailed'))
  }
}

const previewRows = computed(() =>
  (preview.value?.rows ?? []).map((row, i) => ({ ...row, __row: `${i}` })),
)

const previewColumns = computed(() =>
  (preview.value?.columns ?? []).map((c) => ({ colKey: c, title: c })),
)

async function loadPreview() {
  if (!browseId.value || !browseTable.value) return
  previewLoading.value = true
  try {
    const res = await previewConnectionTable(browseId.value, {
      database: browseDb.value || undefined,
      schema: browseSchema.value || undefined,
      table: browseTable.value,
      limit: previewLimit.value,
    })
    preview.value = {
      columns: res.data.columns ?? [],
      column_types: res.data.column_types ?? [],
      rows: res.data.rows ?? [],
      row_count: res.data.row_count ?? 0,
      truncated: res.data.truncated,
    }
  } catch (e: any) {
    MessagePlugin.error(e?.message || t('dataConnections.previewFailed'))
  } finally {
    previewLoading.value = false
  }
}

onMounted(async () => {
  await Promise.all([reload(), loadTypes()])
})
</script>

<style scoped lang="less">
.data-sources-page {
  padding: 20px 24px;
  max-width: 1200px;
}

.data-sources-page__title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.data-sources-page__title-row h2 {
  margin: 0;
  font-size: 20px;
}

.data-sources-page__subtitle {
  color: var(--td-text-color-secondary);
  margin: 8px 0 16px;
}

.loading-container {
  padding: 48px 0;
  text-align: center;
}

.schema-panel {
  margin-top: 28px;
  border-top: 1px solid var(--td-border-level-1-color);
  padding-top: 16px;
}

.schema-panel h3 {
  margin: 0 0 12px;
  font-size: 15px;
}

.schema-panel__preview h4 {
  margin: 0 0 8px;
  font-size: 14px;
}

.empty-state {
  text-align: center;
  padding: 12px 0;
}

.empty-hint {
  color: var(--td-text-color-secondary);
  margin: 8px 0 0;
}

.schema-panel__hint {
  color: var(--td-text-color-secondary);
}

.schema-panel__controls {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
  align-items: center;
  margin-bottom: 12px;
}

.schema-panel__meta {
  color: var(--td-text-color-secondary);
  margin: 0 0 8px;
}

.dialog-section-title {
  font-weight: 600;
  margin: 12px 0 4px;
}

.test-ok {
  color: var(--td-success-color);
}

.test-fail {
  color: var(--td-error-color);
}
</style>
