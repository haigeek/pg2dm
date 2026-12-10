import type {
  ConnectionConfig,
  CreateTaskPayload,
  DataSourceDetail,
  DataSourceInput,
  DataSourceKind,
  DataSourceListResponse,
  DataSourceSummary,
  SchemasResponse,
  TablesResponse,
  TaskListResponse,
  TaskView,
  TestConnectionResponse,
} from './types'
import { withRuntimeBase } from './base'

function errorMessage(payload: unknown, text: string, status: number): string {
  if (payload && typeof payload === 'object' && 'error' in payload) {
    return String((payload as { error: unknown }).error)
  }
  return text || `请求失败（HTTP ${status}）`
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(withRuntimeBase(path), init)
  const text = await response.text()
  let payload: unknown = null
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = null
    }
  }
  if (!response.ok) {
    throw new Error(errorMessage(payload, text, response.status))
  }
  return payload as T
}

function postJSON(body: unknown): RequestInit {
  return {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }
}

function putJSON(body: unknown): RequestInit {
  return {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }
}

export function testConnection(
  kind: 'pg' | 'dm',
  config: ConnectionConfig,
): Promise<TestConnectionResponse> {
  return request<TestConnectionResponse>('/api/connections/test', postJSON({ kind, config }))
}

export function loadSchemas(source: ConnectionConfig): Promise<SchemasResponse> {
  return request<SchemasResponse>('/api/source/schemas', postJSON({ source }))
}

export function loadTables(source: ConnectionConfig, schema: string): Promise<TablesResponse> {
  return request<TablesResponse>('/api/source/tables', postJSON({ source, schema }))
}

export function createTask(payload: CreateTaskPayload): Promise<TaskView> {
  return request<TaskView>('/api/tasks', postJSON(payload))
}

export function listTasks(): Promise<TaskListResponse> {
  return request<TaskListResponse>('/api/tasks')
}

export function getTask(id: string): Promise<TaskView> {
  return request<TaskView>(`/api/tasks/${encodeURIComponent(id)}`)
}

export function listDataSources(kind?: DataSourceKind): Promise<DataSourceListResponse> {
  const query = kind ? `?kind=${encodeURIComponent(kind)}` : ''
  return request<DataSourceListResponse>(`/api/datasources${query}`)
}

export function getDataSource(id: string): Promise<DataSourceDetail> {
  return request<DataSourceDetail>(`/api/datasources/${encodeURIComponent(id)}`)
}

export function createDataSource(payload: DataSourceInput): Promise<DataSourceSummary> {
  return request<DataSourceSummary>('/api/datasources', postJSON(payload))
}

export function updateDataSource(
  id: string,
  payload: DataSourceInput,
): Promise<DataSourceSummary> {
  return request<DataSourceSummary>(
    `/api/datasources/${encodeURIComponent(id)}`,
    putJSON(payload),
  )
}

export function deleteDataSource(id: string): Promise<void> {
  return request<void>(`/api/datasources/${encodeURIComponent(id)}`, { method: 'DELETE' })
}
