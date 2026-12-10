<template>
  <div class="page">
    <PageHeader title="任务列表" desc="标准列表页：页头 + 筛选卡片 + 表格卡片">
      <template #actions>
        <NButton size="small" type="primary">新建任务</NButton>
      </template>
    </PageHeader>

    <div class="stack">
      <NCard size="small">
        <div class="filter-bar">
          <div class="filter-fields">
            <NSelect
              v-model:value="status"
              size="small"
              placeholder="状态"
              clearable
              :options="statusOptions"
              style="width: 130px"
            />
            <NInput
              v-model:value="keyword"
              size="small"
              placeholder="按名称搜索"
              clearable
              style="width: 220px"
            />
          </div>
          <div class="filter-actions">
            <NButton size="small" type="primary">查询</NButton>
            <NButton size="small">重置</NButton>
          </div>
        </div>
      </NCard>

      <NCard size="small">
        <NDataTable
          :columns="columns"
          :data="rows"
          :bordered="false"
          :scroll-x="880"
          :row-key="(row: Row) => row.id"
        />
        <div class="pager">
          <NPagination
            show-size-picker
            :page="1"
            :page-size="20"
            :page-sizes="[10, 20, 50]"
            :item-count="rows.length"
          />
        </div>
      </NCard>
    </div>
  </div>
</template>

<script setup lang="ts">
import { h, ref } from 'vue'
import {
  NButton,
  NCard,
  NDataTable,
  NInput,
  NPagination,
  NSelect,
  type DataTableColumns,
} from 'naive-ui'
import PageHeader from '../components/PageHeader.vue'
import StatusTag from '../components/StatusTag.vue'
import type { StatusMeta } from '../components/types'

interface Row {
  id: number
  name: string
  status: 'draft' | 'running' | 'succeeded' | 'failed'
  createdAt: string
}

const status = ref<string | null>(null)
const keyword = ref('')
const rows = ref<Row[]>([])

const statusOptions = [
  { label: '草稿', value: 'draft' },
  { label: '运行中', value: 'running' },
  { label: '成功', value: 'succeeded' },
  { label: '失败', value: 'failed' },
]

const STATUS_MAP: Record<Row['status'], StatusMeta> = {
  draft: { label: '草稿', type: 'default' },
  running: { label: '运行中', type: 'primary' },
  succeeded: { label: '成功', type: 'success' },
  failed: { label: '失败', type: 'error' },
}

const columns: DataTableColumns<Row> = [
  { title: 'ID', key: 'id', width: 70 },
  { title: '名称', key: 'name', minWidth: 180, ellipsis: { tooltip: true } },
  {
    title: '状态',
    key: 'status',
    width: 100,
    render: (row) => h(StatusTag, { status: row.status, map: STATUS_MAP }),
  },
  { title: '创建时间', key: 'createdAt', width: 180 },
  {
    title: '操作',
    key: 'actions',
    width: 180,
    fixed: 'right',
    render: () =>
      h('div', { class: 'table-actions' }, [
        h(NButton, { size: 'small', quaternary: true, type: 'primary' }, () => '详情'),
        h(NButton, { size: 'small', quaternary: true, type: 'error' }, () => '删除'),
      ]),
  },
]
</script>
