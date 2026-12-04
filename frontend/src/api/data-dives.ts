import { get, del, getDown } from '@/utils/request'

export interface DivePreview {
  id: string
  title: string
  version: number
  card_count: number
  created_by: string
  created_at: string
  updated_at: string
}

interface ApiEnvelope<T> {
  success: boolean
  data: T
}

export function listDives() {
  return get<ApiEnvelope<DivePreview[]>>('/api/v1/data-dives')
}

export function getDive(id: string) {
  return get<ApiEnvelope<DivePreview>>(`/api/v1/data-dives/${id}`)
}

export function deleteDive(id: string) {
  return del<ApiEnvelope<boolean>>(`/api/v1/data-dives/${id}`)
}

export async function openDiveBundle(id: string): Promise<string> {
  const blob = await getDown(`/api/v1/data-dives/${id}/bundle`)
  return URL.createObjectURL(new Blob([blob], { type: 'text/html;charset=utf-8' }))
}
