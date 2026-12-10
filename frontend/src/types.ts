export interface ConnectionConfig {
  host: string
  port: number
  database?: string
  user: string
  password: string
}

export interface ConnectionForm {
  host: string
  port: number | null
  database: string
  user: string
  password: string
}

export interface TestConnectionResponse {
  ok: boolean
  message: string
}

export interface TaskTableResult {
  name: string
  targetName?: string
  status: 'completed' | 'skipped' | 'failed'
  rows: number
  message?: string
}

export interface TaskLogEntry {
  time: string
  level: 'info' | 'warn' | 'error' | string
  message: string
}

export interface TaskView {
  id: string
  status: 'pending' | 'running' | 'success' | 'partial' | 'failed'
  createdAt: string
  startedAt?: string
  finishedAt?: string
  durationMs: number
  sourceSchema: string
  targetSchema: string
  tablesRequested: number
  tablesCompleted: number
  tablesSkipped: number
  tablesFailed: number
  totalRows: number
  uppercaseTableNames: boolean
  uppercaseColumnNames: boolean
  tables: TaskTableResult[]
  logs: TaskLogEntry[]
  error?: string
}

export interface CreateTaskPayload {
  source: ConnectionConfig
  target: ConnectionConfig
  sourceSchema: string
  targetSchema: string
  tables: string[]
  uppercaseTableNames: boolean
  uppercaseColumnNames: boolean
}

export interface TaskListResponse {
  tasks: TaskView[]
}

export interface SchemasResponse {
  schemas: string[]
}

export interface TablesResponse {
  tables: string[]
}

export type DataSourceKind = 'pg' | 'dm'

export interface DataSourceSummary {
  id: string
  name: string
  kind: DataSourceKind
  host: string
  port: number
  database: string
  user: string
  hasPassword: boolean
}

export interface DataSourceDetail {
  id: string
  name: string
  kind: DataSourceKind
  config: ConnectionConfig
}

export interface DataSourceListResponse {
  datasources: DataSourceSummary[]
}

export interface DataSourceInput {
  name: string
  kind: DataSourceKind
  config: ConnectionConfig
}
