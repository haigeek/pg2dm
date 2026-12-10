<template>
  <div class="page">
    <PageHeader
      title="迁移任务"
      desc="任务状态每 2 秒刷新；详情在任务进入终态后停止轮询。"
    >
      <template #actions>
        <NButton size="small" :loading="listLoading" @click="refreshList">刷新列表</NButton>
      </template>
    </PageHeader>

    <div class="stack">
      <NCard size="small">
        <template #header>
          <div class="card-header">
            <span>任务列表</span>
            <span class="muted">实时刷新中</span>
          </div>
        </template>
        <NAlert
          v-if="listError"
          class="list-alert"
          type="error"
          :bordered="false"
          :show-icon="true"
        >
          {{ listError }}
        </NAlert>
        <NDataTable
          v-if="tasks.length > 0"
          :columns="columns"
          :data="tasks"
          :loading="listLoading"
          :row-key="rowKey"
          size="small"
          :bordered="false"
          :scroll-x="980"
        />
        <NEmpty v-else-if="!listLoading" description="还没有迁移任务">
          <template #extra>
            <NButton size="small" type="primary" @click="goCreate">新建迁移</NButton>
          </template>
        </NEmpty>
      </NCard>

      <NCard v-if="selectedId" size="small">
        <template #header>
          <div class="card-header">
            <div class="toolbar">
              <span>任务详情</span>
              <span class="mono">{{ selectedId.slice(0, 8) }}</span>
              <StatusTag v-if="detail" :status="detail.status" :map="statusMap" />
            </div>
            <span class="muted">{{ refreshLabel }}</span>
          </div>
        </template>

        <NAlert
          v-if="detailError"
          type="error"
          :bordered="false"
          :show-icon="true"
        >
          {{ detailError }}
        </NAlert>

        <div v-if="detailLoading && !detail" class="loading-block">
          <NSpin size="small" />
          <span class="muted">正在加载任务详情…</span>
        </div>

        <template v-if="detail">
          <div class="progress-meta">
            <span>
              {{ detail.sourceSchema }} → {{ detail.targetSchema }}
            </span>
            <span class="muted">
              完成 {{ detail.tablesCompleted }} / 请求 {{ detail.tablesRequested }}
            </span>
          </div>
          <NProgress
            type="line"
            :percentage="progressPercent"
            :show-indicator="false"
            :status="progressStatus"
          />
          <div class="toolbar task-settings">
            <NTag size="small" :bordered="false" :type="detail.uppercaseTableNames ? 'info' : 'default'">
              表名转大写：{{ detail.uppercaseTableNames ? '开' : '关' }}
            </NTag>
            <NTag size="small" :bordered="false" :type="detail.uppercaseColumnNames ? 'info' : 'default'">
              字段名转大写：{{ detail.uppercaseColumnNames ? '开' : '关' }}
            </NTag>
          </div>

          <div class="stat-grid">
            <div class="stat-item">
              <span class="stat-label">完成表</span>
              <span class="stat-value">{{ detail.tablesCompleted }}</span>
            </div>
            <div class="stat-item">
              <span class="stat-label">跳过表</span>
              <span class="stat-value">{{ detail.tablesSkipped }}</span>
            </div>
            <div class="stat-item">
              <span class="stat-label">失败表</span>
              <span class="stat-value">{{ detail.tablesFailed }}</span>
            </div>
            <div class="stat-item">
              <span class="stat-label">已提交行</span>
              <span class="stat-value">{{ detail.totalRows.toLocaleString() }}</span>
            </div>
            <div class="stat-item">
              <span class="stat-label">耗时</span>
              <span class="stat-value">{{ formatDuration(detail.durationMs) }}</span>
            </div>
          </div>

          <NAlert
            v-if="detail.error"
            class="detail-alert"
            type="error"
            :bordered="false"
            :show-icon="true"
          >
            {{ detail.error }}
          </NAlert>

          <div class="section-title">表结果</div>
          <NDataTable
            :columns="resultColumns"
            :data="detail.tables"
            :row-key="tableRowKey"
            size="small"
            :bordered="false"
            :scroll-x="720"
          />

          <div class="section-title log-title">
            <span>运行日志</span>
            <span class="muted">{{ detail.logs.length }} 条</span>
          </div>
          <div ref="logBox" class="log-box">
            <p v-if="detail.logs.length === 0" class="log-line muted">暂无日志</p>
            <p v-for="(entry, index) in detail.logs" :key="index" class="log-line">
              <span class="log-time">{{ formatLogTime(entry.time) }}</span>
              <span :class="['log-level', `log-${entry.level}`]">
                {{ entry.level.toUpperCase() }}
              </span>
              <span>{{ entry.message }}</span>
            </p>
          </div>
        </template>
      </NCard>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NDataTable,
  NEmpty,
  NProgress,
  NSpin,
  NTag,
  type DataTableColumns,
} from 'naive-ui'
import { useRoute, useRouter } from 'vue-router'
import { getTask, listTasks } from '../api'
import type { TaskTableResult, TaskView } from '../types'
import { PageHeader, StatusTag, type StatusMeta } from '../ui-template'

const route = useRoute()
const router = useRouter()

const statusMap: Record<string, StatusMeta> = {
  pending: { label: '等待中', type: 'info' },
  running: { label: '运行中', type: 'warning' },
  success: { label: '成功', type: 'success' },
  partial: { label: '部分完成', type: 'warning' },
  failed: { label: '失败', type: 'error' },
  completed: { label: '完成', type: 'success' },
  skipped: { label: '跳过', type: 'info' },
}

const tasks = ref<TaskView[]>([])
const listLoading = ref(true)
const listError = ref('')
const selectedId = ref<string | null>(null)
const detail = ref<TaskView | null>(null)
const detailLoading = ref(false)
const detailError = ref('')
const logBox = ref<HTMLElement | null>(null)

let listTimer: number | undefined
let detailTimer: number | undefined
let disposed = false
let listInFlight = false
let detailInFlightFor: string | null = null
let detailRequestId = 0

function isTerminal(status: string): boolean {
  return status === 'success' || status === 'partial' || status === 'failed'
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function formatTime(value?: string): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleString('zh-CN', { hour12: false })
}

function formatDuration(milliseconds: number): string {
  if (!milliseconds || milliseconds < 0) return '-'
  if (milliseconds < 1000) return `${milliseconds} ms`
  const seconds = milliseconds / 1000
  if (seconds < 60) return `${seconds.toFixed(1)} s`
  const minutes = Math.floor(seconds / 60)
  const rest = Math.round(seconds % 60)
  return `${minutes} 分 ${rest} 秒`
}

function formatLogTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleTimeString('zh-CN', { hour12: false })
}

function rowKey(row: TaskView): string {
  return row.id
}

function tableRowKey(row: TaskTableResult): string {
  return row.name
}

const columns = computed<DataTableColumns<TaskView>>(() => [
  {
    title: '任务',
    key: 'id',
    width: 100,
    render: (row) => h('span', { class: 'mono' }, row.id.slice(0, 8)),
  },
  {
    title: '状态',
    key: 'status',
    width: 100,
    render: (row) => h(StatusTag, { status: row.status, map: statusMap }),
  },
  {
    title: 'Schema',
    key: 'schema',
    render: (row) => `${row.sourceSchema} → ${row.targetSchema}`,
  },
  {
    title: '表',
    key: 'tables',
    width: 110,
    render: (row) => `${row.tablesCompleted}/${row.tablesRequested}`,
  },
  {
    title: '已提交行',
    key: 'rows',
    width: 110,
    render: (row) => row.totalRows.toLocaleString(),
  },
  {
    title: '耗时',
    key: 'duration',
    width: 100,
    render: (row) => formatDuration(row.durationMs),
  },
  {
    title: '创建时间',
    key: 'createdAt',
    width: 170,
    render: (row) => formatTime(row.createdAt),
  },
  {
    title: '操作',
    key: 'actions',
    width: 90,
    fixed: 'right',
    render: (row) =>
      h(
        NButton,
        {
          size: 'small',
          quaternary: true,
          type: selectedId.value === row.id ? 'primary' : 'default',
          onClick: () => void selectTask(row.id),
        },
        { default: () => (selectedId.value === row.id ? '查看中' : '查看') },
      ),
  },
])

const resultColumns: DataTableColumns<TaskTableResult> = [
  { title: '源表名', key: 'name', ellipsis: { tooltip: true } },
  {
    title: '目标表名',
    key: 'targetName',
    minWidth: 140,
    render: (row) => row.targetName || '—',
  },
  {
    title: '状态',
    key: 'status',
    width: 90,
    render: (row) => h(StatusTag, { status: row.status, map: statusMap }),
  },
  {
    title: '行数',
    key: 'rows',
    width: 100,
    render: (row) => row.rows.toLocaleString(),
  },
  { title: '说明', key: 'message', ellipsis: { tooltip: true } },
]

const progressPercent = computed(() => {
  const view = detail.value
  if (!view || view.tablesRequested === 0) return 0
  const done = view.tablesCompleted + view.tablesSkipped + view.tablesFailed
  return Math.min(100, Math.round((done / view.tablesRequested) * 100))
})

const progressStatus = computed<'default' | 'success' | 'warning' | 'error'>(() => {
  const status = detail.value?.status
  if (status === 'success') return 'success'
  if (status === 'partial') return 'warning'
  if (status === 'failed') return 'error'
  return 'default'
})

const refreshLabel = computed(() => {
  if (!detail.value) return detailLoading.value ? '加载中…' : ''
  return isTerminal(detail.value.status) ? '已停止刷新' : '每 2 秒刷新'
})

async function refreshList() {
  if (disposed || listInFlight) return
  listInFlight = true
  try {
    const result = await listTasks()
    if (disposed) return
    tasks.value = result.tasks
    listError.value = ''
  } catch (error) {
    if (disposed) return
    listError.value = errorText(error)
  } finally {
    listInFlight = false
    if (!disposed) {
      listLoading.value = false
    }
  }
}

function stopDetailPolling() {
  if (detailTimer !== undefined) {
    window.clearInterval(detailTimer)
    detailTimer = undefined
  }
}

async function refreshDetail(id: string) {
  if (disposed || selectedId.value !== id) return
  if (detailInFlightFor === id) return
  detailInFlightFor = id
  const requestId = ++detailRequestId
  if (!detail.value) detailLoading.value = true
  try {
    const view = await getTask(id)
    if (disposed || selectedId.value !== id || requestId !== detailRequestId) return
    detail.value = view
    detailError.value = ''
    if (isTerminal(view.status)) {
      stopDetailPolling()
    }
  } catch (error) {
    if (disposed || selectedId.value !== id || requestId !== detailRequestId) return
    detailError.value = errorText(error)
    stopDetailPolling()
  } finally {
    if (detailInFlightFor === id) {
      detailInFlightFor = null
    }
    if (!disposed && selectedId.value === id && requestId === detailRequestId) {
      detailLoading.value = false
    }
  }
}

async function selectTask(id: string) {
  if (disposed) return
  selectedId.value = id
  detail.value = null
  detailError.value = ''
  stopDetailPolling()
  await refreshDetail(id)
  if (disposed || selectedId.value !== id || detailError.value) return
  const currentDetail = detail.value as TaskView | null
  if (!currentDetail || !isTerminal(currentDetail.status)) {
    detailTimer = window.setInterval(() => {
      void refreshDetail(id)
    }, 2000)
  }
}

function goCreate() {
  void router.push({ name: 'new' })
}

watch(
  () => {
    const logs = detail.value?.logs
    if (!logs || logs.length === 0) return ''
    const latest = logs[logs.length - 1]
    return `${logs.length}|${latest.time}|${latest.level}|${latest.message}`
  },
  () => {
    void nextTick(() => {
      if (logBox.value) {
        logBox.value.scrollTop = logBox.value.scrollHeight
      }
    })
  },
)

onMounted(() => {
  disposed = false
  void refreshList()
  listTimer = window.setInterval(() => {
    void refreshList()
  }, 2000)
  const initialId = route.query.id
  if (typeof initialId === 'string' && initialId) {
    void selectTask(initialId)
  }
})

onUnmounted(() => {
  disposed = true
  if (listTimer !== undefined) {
    window.clearInterval(listTimer)
    listTimer = undefined
  }
  stopDetailPolling()
})
</script>

<style scoped>
.list-alert {
  margin-bottom: var(--ui-space-3);
}

.loading-block {
  display: flex;
  gap: var(--ui-space-2);
  align-items: center;
  padding: var(--ui-space-4) 0;
}

.stat-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: var(--ui-space-3);
  margin: var(--ui-space-4) 0;
}

.task-settings {
  margin-top: var(--ui-space-3);
}

.stat-item {
  display: flex;
  flex-direction: column;
  gap: var(--ui-space-1);
  padding: var(--ui-space-3);
  border: 1px solid var(--ui-border-color);
  border-radius: var(--ui-radius-md);
  background: var(--ui-bg-soft);
}

.stat-label {
  color: var(--ui-text-muted);
  font-size: var(--ui-font-size-muted);
}

.stat-value {
  font-size: var(--ui-font-size-title);
  font-weight: 600;
}

.detail-alert {
  margin-bottom: var(--ui-space-3);
}

.section-title {
  margin: var(--ui-space-4) 0 var(--ui-space-2);
  font-weight: 600;
}

.log-title {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
}

.log-time {
  margin-right: var(--ui-space-2);
  color: var(--ui-log-muted);
}

.log-level {
  display: inline-block;
  min-width: 44px;
  margin-right: var(--ui-space-2);
}

.log-error {
  color: var(--ui-color-error-text);
}

.log-warn {
  color: var(--ui-color-warning-text);
}

.log-info {
  color: var(--ui-color-primary);
}

@media (max-width: 900px) {
  .stat-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .stat-grid {
    grid-template-columns: 1fr;
  }
}
</style>
