<template>
  <div class="page">
    <PageHeader
      title="数据源管理"
      desc="保存常用 PostgreSQL/达梦连接配置；密码以明文存放在后端配置文件，请妥善保管。"
    >
      <template #actions>
        <NButton size="small" :loading="listLoading" @click="refreshList">刷新</NButton>
        <NButton size="small" type="primary" @click="openCreate">新建数据源</NButton>
      </template>
    </PageHeader>

    <div class="stack">
      <NAlert
        v-if="listError"
        type="error"
        :bordered="false"
        :show-icon="true"
      >
        {{ listError }}
      </NAlert>

      <NCard size="small">
        <template #header>
          <div class="card-header">
            <span>已保存数据源</span>
            <span class="muted">当前 {{ dataSources.length }} 条</span>
          </div>
        </template>
        <NDataTable
          v-if="dataSources.length > 0"
          :columns="columns"
          :data="dataSources"
          :loading="listLoading"
          :row-key="rowKey"
          size="small"
          :bordered="false"
          :scroll-x="980"
        />
        <NEmpty v-else-if="!listLoading" description="还没有保存的数据源">
          <template #extra>
            <NButton size="small" type="primary" @click="openCreate">新建数据源</NButton>
          </template>
        </NEmpty>
      </NCard>
    </div>

    <NModal
      :show="modalVisible"
      preset="card"
      :title="modalTitle"
      :style="{ width: 'min(640px, calc(100vw - 24px))' }"
      :closable="!saving"
      :mask-closable="!saving"
      :close-on-esc="!saving"
      @update:show="onModalShow"
      @after-leave="resetModal"
    >
      <div v-if="modalLoading" class="loading-block">
        <NSpin size="small" />
        <span class="muted">正在加载数据源…</span>
      </div>
      <NForm
        v-else
        size="small"
        label-placement="top"
        :show-feedback="false"
      >
        <div class="form-grid">
          <NFormItem label="名称">
            <NInput v-model:value="form.name" maxlength="100" placeholder="例如 生产库" />
          </NFormItem>
          <NFormItem label="类型">
            <NSelect
              v-model:value="form.kind"
              :options="kindOptions"
              @update:value="onKindChange"
            />
          </NFormItem>
          <NFormItem label="主机">
            <NInput v-model:value="form.host" placeholder="127.0.0.1" />
          </NFormItem>
          <NFormItem label="端口">
            <NInputNumber
              v-model:value="form.port"
              :min="1"
              :max="65535"
              :show-button="false"
              style="width: 100%"
            />
          </NFormItem>
          <NFormItem :label="form.kind === 'pg' ? '数据库' : '数据库（可选）'">
            <NInput v-model:value="form.database" placeholder="database" />
          </NFormItem>
          <NFormItem label="用户名">
            <NInput v-model:value="form.user" placeholder="用户名" />
          </NFormItem>
          <NFormItem label="密码" class="span-2">
            <NInput
              v-model:value="form.password"
              type="password"
              show-password-on="click"
              placeholder="允许为空"
            />
          </NFormItem>
        </div>
      </NForm>
      <NAlert
        v-if="modalError"
        class="modal-alert"
        type="error"
        :bordered="false"
        :show-icon="true"
      >
        {{ modalError }}
      </NAlert>

      <template #footer>
        <div class="toolbar modal-footer">
          <div class="spacer"></div>
          <NButton size="small" :disabled="saving" @click="closeModal">取消</NButton>
          <NButton
            size="small"
            type="primary"
            :loading="saving"
            :disabled="modalLoading"
            @click="saveDataSource"
          >
            保存
          </NButton>
        </div>
      </template>
    </NModal>
  </div>
</template>

<script setup lang="ts">
import { computed, h, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NDataTable,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NModal,
  NSelect,
  NSpin,
  NTag,
  useDialog,
  useMessage,
  type DataTableColumns,
  type SelectOption,
} from 'naive-ui'
import {
  createDataSource,
  deleteDataSource,
  getDataSource,
  listDataSources,
  testConnection,
  updateDataSource,
} from '../api'
import type {
  ConnectionConfig,
  ConnectionForm,
  DataSourceKind,
  DataSourceSummary,
} from '../types'
import { PageHeader } from '../ui-template'

interface DataSourceForm extends ConnectionForm {
  name: string
  kind: DataSourceKind
}

const message = useMessage()
const dialog = useDialog()

const dataSources = ref<DataSourceSummary[]>([])
const listLoading = ref(true)
const listError = ref('')
const testingId = ref<string | null>(null)
const deletingId = ref<string | null>(null)

const modalVisible = ref(false)
const modalLoading = ref(false)
const modalError = ref('')
const saving = ref(false)
const editingId = ref<string | null>(null)

let listRequest = 0
let detailRequest = 0
let modalSession = 0
let disposed = false

const form = reactive<DataSourceForm>({
  name: '',
  kind: 'pg',
  host: '127.0.0.1',
  port: 5432,
  database: '',
  user: '',
  password: '',
})

const kindOptions: SelectOption[] = [
  { label: 'PostgreSQL (pg)', value: 'pg' },
  { label: '达梦 (dm)', value: 'dm' },
]

const modalTitle = computed(() => (editingId.value ? '编辑数据源' : '新建数据源'))

function rowKey(row: DataSourceSummary): string {
  return row.id
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function resetForm(kind: DataSourceKind) {
  form.name = ''
  form.kind = kind
  form.host = '127.0.0.1'
  form.port = kind === 'pg' ? 5432 : 5236
  form.database = ''
  form.user = ''
  form.password = ''
}

function fillForm(detail: {
  name: string
  kind: DataSourceKind
  config: ConnectionConfig
}) {
  form.name = detail.name
  form.kind = detail.kind
  form.host = detail.config.host
  form.port = detail.config.port
  form.database = detail.config.database ?? ''
  form.user = detail.config.user
  form.password = detail.config.password
}

function onKindChange(value: DataSourceKind) {
  form.kind = value
  if (value === 'pg' && form.port === 5236) {
    form.port = 5432
  } else if (value === 'dm' && form.port === 5432) {
    form.port = 5236
  }
}

function openCreate() {
  if (saving.value) return
  modalSession++
  detailRequest++
  editingId.value = null
  modalError.value = ''
  modalLoading.value = false
  resetForm('pg')
  modalVisible.value = true
}

async function openEdit(id: string) {
  if (saving.value) return
  modalSession++
  const requestId = ++detailRequest
  editingId.value = id
  modalVisible.value = true
  modalLoading.value = true
  modalError.value = ''
  resetForm('pg')
  try {
    const detail = await getDataSource(id)
    if (disposed || requestId !== detailRequest || !modalVisible.value) return
    fillForm(detail)
  } catch (error) {
    if (disposed || requestId !== detailRequest || !modalVisible.value) return
    modalError.value = errorText(error)
  } finally {
    if (!disposed && requestId === detailRequest) {
      modalLoading.value = false
    }
  }
}

function onModalShow(value: boolean) {
  if (!value && saving.value) return
  if (!value) {
    modalSession++
    detailRequest++
  }
  modalVisible.value = value
}

function closeModal() {
  if (saving.value) return
  modalSession++
  detailRequest++
  modalVisible.value = false
}

function closeModalAfterSave() {
  modalSession++
  detailRequest++
  modalVisible.value = false
}

function resetModal() {
  if (modalVisible.value) return
  editingId.value = null
  modalLoading.value = false
  modalError.value = ''
  saving.value = false
  resetForm('pg')
}

function validateForm(): string {
  const name = form.name.trim()
  if (!name) return '请填写名称'
  if ([...name].length > 100) return '名称不能超过 100 个字符'
  if (!form.host.trim()) return '请填写主机'
  if (!form.port || form.port < 1 || form.port > 65535) return '请填写 1-65535 的端口'
  if (form.kind === 'pg' && !form.database.trim()) return 'PG 数据源必须填写数据库名'
  if (!form.user.trim()) return '请填写用户名'
  return ''
}

function buildPayload() {
  return {
    name: form.name.trim(),
    kind: form.kind,
    config: {
      host: form.host.trim(),
      port: form.port ?? 0,
      database: form.database.trim(),
      user: form.user.trim(),
      password: form.password,
    },
  }
}

async function saveDataSource() {
  if (saving.value) return
  const validationError = validateForm()
  if (validationError) {
    modalError.value = validationError
    return
  }
  modalError.value = ''
  const session = modalSession
  let saved = false
  saving.value = true
  try {
    if (editingId.value) {
      await updateDataSource(editingId.value, buildPayload())
    } else {
      await createDataSource(buildPayload())
    }
    if (disposed || session !== modalSession || !modalVisible.value) return
    message.success(editingId.value ? '数据源已保存' : '数据源已创建')
    closeModalAfterSave()
    saved = true
  } catch (error) {
    if (!disposed && session === modalSession && modalVisible.value) {
      modalError.value = errorText(error)
    }
  } finally {
    saving.value = false
  }
  if (saved) {
    await refreshList()
  }
}

async function refreshList() {
  if (disposed) return
  const requestId = ++listRequest
  listLoading.value = true
  try {
    const result = await listDataSources()
    if (disposed || requestId !== listRequest) return
    dataSources.value = result.datasources
    listError.value = ''
  } catch (error) {
    if (disposed || requestId !== listRequest) return
    listError.value = errorText(error)
  } finally {
    if (!disposed && requestId === listRequest) {
      listLoading.value = false
    }
  }
}

async function testDataSourceRow(row: DataSourceSummary) {
  if (testingId.value) return
  testingId.value = row.id
  try {
    const detail = await getDataSource(row.id)
    const result = await testConnection(detail.kind, detail.config)
    if (disposed) return
    if (result.ok) {
      message.success(`${row.name}：${result.message}`)
    } else {
      message.error(`${row.name}：${result.message}`)
    }
  } catch (error) {
    if (!disposed) {
      message.error(errorText(error))
    }
  } finally {
    if (testingId.value === row.id) {
      testingId.value = null
    }
  }
}

function confirmDelete(row: DataSourceSummary) {
  dialog.warning({
    title: '删除数据源',
    content: `确定删除“${row.name}”吗？已创建任务不受影响。`,
    positiveText: '删除',
    negativeText: '取消',
    onPositiveClick: async () => {
      if (deletingId.value) return false
      deletingId.value = row.id
      try {
        await deleteDataSource(row.id)
        message.success('数据源已删除')
        if (editingId.value === row.id) {
          closeModal()
        }
        await refreshList()
        return true
      } catch (error) {
        message.error(errorText(error))
        return false
      } finally {
        deletingId.value = null
      }
    },
  })
}

const columns = computed<DataTableColumns<DataSourceSummary>>(() => [
  {
    title: '名称',
    key: 'name',
    minWidth: 140,
    ellipsis: { tooltip: true },
  },
  {
    title: '类型',
    key: 'kind',
    width: 90,
    render: (row) =>
      h(
        NTag,
        {
          size: 'small',
          bordered: false,
          type: row.kind === 'pg' ? 'success' : 'info',
        },
        { default: () => (row.kind === 'pg' ? 'PG' : 'DM') },
      ),
  },
  {
    title: '主机',
    key: 'host',
    minWidth: 170,
    render: (row) => h('span', { class: 'mono' }, `${row.host}:${row.port}`),
  },
  {
    title: '数据库',
    key: 'database',
    minWidth: 120,
    render: (row) => row.database || '-',
  },
  {
    title: '用户名',
    key: 'user',
    minWidth: 120,
    ellipsis: { tooltip: true },
  },
  {
    title: '操作',
    key: 'actions',
    width: 260,
    fixed: 'right',
    render: (row) =>
      h('div', { class: 'table-actions' }, [
        h(
          NButton,
          {
            size: 'small',
            quaternary: true,
            onClick: () => void openEdit(row.id),
          },
          { default: () => '编辑' },
        ),
        h(
          NButton,
          {
            size: 'small',
            quaternary: true,
            loading: testingId.value === row.id,
            disabled: testingId.value !== null && testingId.value !== row.id,
            onClick: () => void testDataSourceRow(row),
          },
          { default: () => '测试连接' },
        ),
        h(
          NButton,
          {
            size: 'small',
            quaternary: true,
            type: 'error',
            loading: deletingId.value === row.id,
            disabled: deletingId.value !== null && deletingId.value !== row.id,
            onClick: () => confirmDelete(row),
          },
          { default: () => '删除' },
        ),
      ]),
  },
])

watch(
  () => [
    form.name,
    form.kind,
    form.host,
    form.port,
    form.database,
    form.user,
    form.password,
  ],
  () => {
    if (!modalLoading.value) {
      modalError.value = ''
    }
  },
)

onMounted(() => {
  disposed = false
  void refreshList()
})

onUnmounted(() => {
  disposed = true
  listRequest++
  detailRequest++
})
</script>

<style scoped>
.loading-block {
  display: flex;
  gap: var(--ui-space-2);
  align-items: center;
  padding: var(--ui-space-4) 0;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--ui-space-4);
}

.span-2 {
  grid-column: 1 / -1;
}

.modal-alert {
  margin-top: var(--ui-space-3);
}

.modal-footer {
  width: 100%;
}

@media (max-width: 640px) {
  .form-grid {
    grid-template-columns: 1fr;
  }

  .span-2 {
    grid-column: auto;
  }
}
</style>
