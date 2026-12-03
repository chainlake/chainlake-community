import { get, post, put, del } from '@/utils/request'

export interface ConnectorTypeParam {
  name: string
  type: string
  label: string
  required: boolean
  default: unknown
  description?: string
  tags?: string[]
}

export interface ConnectorType {
  name: string
  label: string
  parameters: ConnectorTypeParam[]
  supports_schemas: boolean
  supports_catalogs: boolean
}

export interface DataConnection {
  id: string
  name: string
  db_type: string
  status: string
  last_tested_at: string | null
  last_test_ok: boolean
  error_message?: string
  config_preview?: Record<string, string>
  created_by: string
  created_at: string
  updated_at: string
}

export interface ConnectorTablePreview {
  columns: string[]
  column_types: string[]
  rows: Array<Record<string, unknown>>
  row_count: number
  stats?: Record<string, number>
  truncated?: boolean
}

interface ApiEnvelope<T> {
  success: boolean
  data: T
}

export function listDataConnections() {
  return get<ApiEnvelope<DataConnection[]>>('/api/v1/data-connections')
}

export function getDataConnection(id: string) {
  return get<ApiEnvelope<DataConnection>>(`/api/v1/data-connections/${id}`)
}

export function createDataConnection(payload: { name: string; db_type: string; config: Record<string, string> }) {
  return post<ApiEnvelope<DataConnection>>('/api/v1/data-connections', payload)
}

export function updateDataConnection(id: string, payload: { name?: string; config?: Record<string, string> }) {
  return put<ApiEnvelope<DataConnection>>(`/api/v1/data-connections/${id}`, payload)
}

export function deleteDataConnection(id: string) {
  return del<ApiEnvelope<boolean>>(`/api/v1/data-connections/${id}`)
}

export function testDataConnection(payload: { db_type: string; config: Record<string, string> }) {
  return post<ApiEnvelope<{ ok: boolean }>>('/api/v1/data-connections/test', payload)
}

export function listConnectorTypes() {
  return get<ApiEnvelope<ConnectorType[]>>('/api/v1/data-connections/connector-types')
}

export function getConnectionTree(id: string, database?: string) {
  const suffix = database ? `?database=${encodeURIComponent(database)}` : ''
  return get<ApiEnvelope<Record<string, unknown>>>(`/api/v1/data-connections/${id}/tree${suffix}`)
}

export function listConnectionTables(id: string, params: { database?: string; schema?: string } = {}) {
  const query = new URLSearchParams()
  if (params.database) query.set('database', params.database)
  if (params.schema) query.set('schema', params.schema)
  const suffix = query.toString() ? `?${query.toString()}` : ''
  return get<ApiEnvelope<Array<{ name?: string; type?: string }>>>(`/api/v1/data-connections/${id}/tables${suffix}`)
}

export function previewConnectionTable(
  id: string,
  params: { database?: string; schema?: string; table: string; limit?: number },
) {
  const query = new URLSearchParams()
  if (params.database) query.set('database', params.database)
  if (params.schema) query.set('schema', params.schema)
  query.set('table', params.table)
  query.set('limit', String(params.limit ?? 10))
  return get<ApiEnvelope<ConnectorTablePreview>>(`/api/v1/data-connections/${id}/preview?${query.toString()}`)
}

export function executeConnectionQuery(id: string, payload: { sql: string; max_rows?: number }) {
  return post<ApiEnvelope<ConnectorTablePreview>>(`/api/v1/data-connections/${id}/execute`, payload)
}
