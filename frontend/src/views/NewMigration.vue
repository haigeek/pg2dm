<template>
  <div class="page">
    <PageHeader
      title="新建迁移"
      desc="从 PostgreSQL 普通表复制到已存在的达梦 schema；同名表自动跳过，不覆盖目标数据。"
    >
      <template #actions>
        <NButton
          type="primary"
          size="small"
          :loading="creating"
          :disabled="!canSubmit"
          @click="onCreate"
        >
          创建迁移任务
        </NButton>
      </template>
    </PageHeader>

    <div class="stack">
      <NAlert
        v-if="dataSourceError"
        type="warning"
        :bordered="false"
        :show-icon="true"
      >
        {{ dataSourceError }}；仍可手工填写连接信息。
      </NAlert>
      <div class="connection-grid">
        <NCard size="small" title="源 PostgreSQL">
          <template #header-extra>
            <NTag size="small" :bordered="false">源</NTag>
          </template>
          <div class="datasource-picker-label muted">已保存数据源</div>
          <div class="datasource-picker">
            <NSelect
              v-model:value="sourceDataSourceId"
              class="datasource-select"
              clearable
              :options="sourceDataSourceOptions"
              :loading="dataSourceLoading"
              placeholder="选择已保存的 PG 数据源"
              @update:value="onSelectSourceDataSource"
            />
            <NButton size="small" :loading="dataSourceLoading" @click="refreshDataSources">
              刷新
            </NButton>
          </div>
          <NForm size="small" label-placement="top" :show-feedback="false">
            <div class="form-grid">
              <NFormItem label="主机">
                <NInput v-model:value="source.host" placeholder="127.0.0.1" />
              </NFormItem>
              <NFormItem label="端口">
                <NInputNumber
                  v-model:value="source.port"
                  :min="1"
                  :max="65535"
                  :show-button="false"
                  style="width: 100%"
                />
              </NFormItem>
              <NFormItem label="数据库">
                <NInput v-model:value="source.database" placeholder="postgres" />
              </NFormItem>
              <NFormItem label="用户名">
                <NInput v-model:value="source.user" placeholder="postgres" />
              </NFormItem>
              <NFormItem label="密码" class="span-2">
                <NInput
                  v-model:value="source.password"
                  type="password"
                  show-password-on="click"
                  placeholder="仅保存在当前页面内存中"
                />
              </NFormItem>
            </div>
          </NForm>

          <div class="toolbar connection-actions">
            <NButton size="small" :loading="sourceTesting" @click="onTestSource">测试连接</NButton>
            <NButton size="small" :loading="schemaLoading" @click="onLoadSchemas">加载 Schema</NButton>
          </div>
          <NAlert
            v-if="sourceTest"
            class="test-alert"
            :type="sourceTest.ok ? 'success' : 'error'"
            :bordered="false"
            :show-icon="true"
          >
            {{ sourceTest.message }}
          </NAlert>
          <NAlert
            v-if="schemaError"
            class="test-alert"
            type="error"
            :bordered="false"
            :show-icon="true"
          >
            {{ schemaError }}
          </NAlert>

          <NDivider />

          <NForm class="schema-form" size="small" label-placement="top" :show-feedback="false">
            <NFormItem label="源 Schema">
              <NSelect
                v-model:value="sourceSchema"
                :options="schemaOptions"
                :loading="schemaLoading"
                placeholder="先测试连接或加载 Schema"
                @update:value="onSchemaChange"
              />
            </NFormItem>
            <NFormItem>
              <template #label>
                <div class="table-label">
                  <span>表（已选 {{ selectedTables.length }}）</span>
                  <NCheckbox
                    size="small"
                    :checked="allTablesSelected"
                    :indeterminate="someTablesSelected"
                    :disabled="tableNames.length === 0"
                    @update:checked="onToggleAllTables"
                  >
                    全选
                  </NCheckbox>
                </div>
              </template>
              <NSelect
                v-model:value="selectedTables"
                multiple
                filterable
                :options="tableOptions"
                :loading="tableLoading"
                :disabled="!sourceSchema"
                :max-tag-count="6"
                placeholder="选择一个或多个表"
              />
            </NFormItem>
          </NForm>
          <NAlert
            v-if="tableError"
            class="test-alert"
            type="error"
            :bordered="false"
            :show-icon="true"
          >
            {{ tableError }}
          </NAlert>
          <NEmpty
            v-if="sourceSchema && tablesLoaded && tableNames.length === 0"
            size="small"
            description="该 schema 下没有普通非分区表"
          />
          <p v-else-if="sourceSchema" class="muted table-hint">
            共 {{ tableNames.length }} 张可选表；目标表同名时整表跳过。
          </p>
        </NCard>

        <NCard size="small" title="目标达梦">
          <template #header-extra>
            <NTag size="small" :bordered="false" type="info">目标</NTag>
          </template>
          <div class="datasource-picker-label muted">已保存数据源</div>
          <div class="datasource-picker">
            <NSelect
              v-model:value="targetDataSourceId"
              class="datasource-select"
              clearable
              :options="targetDataSourceOptions"
              :loading="dataSourceLoading"
              placeholder="选择已保存的 DM 数据源"
              @update:value="onSelectTargetDataSource"
            />
            <NButton size="small" :loading="dataSourceLoading" @click="refreshDataSources">
              刷新
            </NButton>
          </div>
          <NForm size="small" label-placement="top" :show-feedback="false">
            <div class="form-grid">
              <NFormItem label="主机">
                <NInput v-model:value="target.host" placeholder="127.0.0.1" />
              </NFormItem>
              <NFormItem label="端口">
                <NInputNumber
                  v-model:value="target.port"
                  :min="1"
                  :max="65535"
                  :show-button="false"
                  style="width: 100%"
                />
              </NFormItem>
              <NFormItem label="数据库（可选）">
                <NInput v-model:value="target.database" placeholder="DM 连接可留空" />
              </NFormItem>
              <NFormItem label="用户名">
                <NInput v-model:value="target.user" placeholder="SYSDBA" />
              </NFormItem>
              <NFormItem label="密码" class="span-2">
                <NInput
                  v-model:value="target.password"
                  type="password"
                  show-password-on="click"
                  placeholder="仅保存在当前页面内存中"
                />
              </NFormItem>
            </div>
          </NForm>
          <div class="toolbar connection-actions">
            <NButton size="small" :loading="targetTesting" @click="onTestTarget">测试连接</NButton>
          </div>
          <NAlert
            v-if="targetTest"
            class="test-alert"
            :type="targetTest.ok ? 'success' : 'error'"
            :bordered="false"
            :show-icon="true"
          >
            {{ targetTest.message }}
          </NAlert>

          <NDivider />

          <NForm class="schema-form" size="small" label-placement="top" :show-feedback="false">
            <NFormItem label="目标 Schema（必须已存在）">
              <NInput v-model:value="targetSchema" placeholder="例如 SYSDBA" />
            </NFormItem>
          </NForm>
          <p class="muted field-help">
            本工具不会创建 schema、默认值、外键、普通索引或序列，也不会覆盖同名表。
          </p>
        </NCard>
      </div>

      <NCard size="small" title="迁移设置">
        <div class="migration-settings">
          <NCheckbox v-model:checked="uppercaseTableNames">表名转大写</NCheckbox>
          <NCheckbox v-model:checked="uppercaseColumnNames">字段名转大写</NCheckbox>
        </div>
        <p class="muted field-help">
          两个选项独立生效，仅转换目标达梦表名/列名；源 schema 与 PostgreSQL 读取始终保持原大小写。
        </p>
      </NCard>

      <NCard size="small" title="迁移范围">
        <ul class="scope-list">
          <li>仅迁移 PostgreSQL 普通非分区表，按选择顺序逐表串行执行。</li>
          <li>每 500 行提交一次；失败时回滚当前批次，并删除本任务新建的失败表。</li>
          <li>numeric 仅支持精度不超过 38 的定长定义；无精度 numeric、数组和空间类型整表跳过。</li>
          <li>带时区时间转为含偏移文本；布尔值写为 0/1；自增列按普通整数复制。</li>
        </ul>
      </NCard>
    </div>

  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onUnmounted, reactive, ref, watch } from 'vue'
import {
  NAlert,
  NButton,
  NCard,
  NCheckbox,
  NDivider,
  NEmpty,
  NForm,
  NFormItem,
  NInput,
  NInputNumber,
  NSelect,
  NTag,
  useMessage,
  type SelectOption,
} from 'naive-ui'
import { useRouter } from 'vue-router'
import {
  createTask,
  getDataSource,
  listDataSources,
  loadSchemas,
  loadTables,
  testConnection,
} from '../api'
import type {
  ConnectionConfig,
  ConnectionForm,
  DataSourceSummary,
  TestConnectionResponse,
} from '../types'
import { PageHeader } from '../ui-template'

defineOptions({ name: 'NewMigration' })

const router = useRouter()
const message = useMessage()

function emptyForm(port: number): ConnectionForm {
  return { host: '127.0.0.1', port, database: '', user: '', password: '' }
}

const source = reactive<ConnectionForm>(emptyForm(5432))
const target = reactive<ConnectionForm>(emptyForm(5236))

const sourceSchema = ref<string | null>(null)
const targetSchema = ref('')
const schemas = ref<string[]>([])
const tableNames = ref<string[]>([])
const selectedTables = ref<string[]>([])
const tablesLoaded = ref(false)
const uppercaseTableNames = ref(true)
const uppercaseColumnNames = ref(true)

const allTablesSelected = computed(
  () => tableNames.value.length > 0 && selectedTables.value.length === tableNames.value.length,
)
const someTablesSelected = computed(
  () => selectedTables.value.length > 0 && selectedTables.value.length < tableNames.value.length,
)

// 全选/取消全选：勾选时按表列表顺序全部选中，取消时清空选择
function onToggleAllTables(checked: boolean) {
  selectedTables.value = checked ? [...tableNames.value] : []
}

const sourceTesting = ref(false)
const targetTesting = ref(false)
const schemaLoading = ref(false)
const tableLoading = ref(false)
const creating = ref(false)

const sourceTest = ref<TestConnectionResponse | null>(null)
const targetTest = ref<TestConnectionResponse | null>(null)
const schemaError = ref('')
const tableError = ref('')

const savedDataSources = ref<DataSourceSummary[]>([])
const sourceDataSourceId = ref<string | null>(null)
const targetDataSourceId = ref<string | null>(null)
const dataSourceLoading = ref(false)
const dataSourceError = ref('')

let sourceEpoch = 0
let sourceTestRequest = 0
let schemaRequest = 0
let tableRequest = 0
let targetTestRequest = 0
let dataSourceListRequest = 0
let sourceDataSourceRequest = 0
let targetDataSourceRequest = 0
let sourceSelectedConfigKey = ''
let targetSelectedConfigKey = ''
let pageDisposed = false

const schemaOptions = computed<SelectOption[]>(() =>
  schemas.value.map((name) => ({ label: name, value: name })),
)
const tableOptions = computed<SelectOption[]>(() =>
  tableNames.value.map((name) => ({ label: name, value: name })),
)
const sourceDataSourceOptions = computed<SelectOption[]>(() =>
  savedDataSources.value
    .filter((item) => item.kind === 'pg')
    .map((item) => ({ label: `${item.name}（${item.host}:${item.port}）`, value: item.id })),
)
const targetDataSourceOptions = computed<SelectOption[]>(() =>
  savedDataSources.value
    .filter((item) => item.kind === 'dm')
    .map((item) => ({ label: `${item.name}（${item.host}:${item.port}）`, value: item.id })),
)
const canSubmit = computed(
  () =>
    !creating.value &&
    Boolean(sourceSchema.value) &&
    selectedTables.value.length > 0 &&
    targetSchema.value.trim().length > 0,
)

function toConfig(form: ConnectionForm): ConnectionConfig {
  return {
    host: form.host.trim(),
    port: form.port ?? 0,
    database: form.database.trim(),
    user: form.user.trim(),
    password: form.password,
  }
}

function validateConnection(form: ConnectionForm, needDatabase: boolean): string {
  if (!form.host.trim()) return '请填写主机'
  if (!form.port || form.port < 1 || form.port > 65535) return '请填写 1-65535 的端口'
  if (!form.user.trim()) return '请填写用户名'
  if (needDatabase && !form.database.trim()) return '请填写数据库名'
  return ''
}

function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error)
}

function connectionKey(form: ConnectionForm): string {
  return [form.host, form.port, form.database, form.user, form.password].join('\u0000')
}

function connectionConfigKey(config: ConnectionConfig): string {
  return [
    config.host,
    config.port,
    config.database ?? '',
    config.user,
    config.password,
  ].join('\u0000')
}

function applyConnectionConfig(form: ConnectionForm, config: ConnectionConfig) {
  form.host = config.host
  form.port = config.port
  form.database = config.database ?? ''
  form.user = config.user
  form.password = config.password
}

function pruneDataSourceSelections() {
  if (
    sourceDataSourceId.value &&
    !savedDataSources.value.some(
      (item) => item.id === sourceDataSourceId.value && item.kind === 'pg',
    )
  ) {
    sourceDataSourceId.value = null
    sourceSelectedConfigKey = ''
    sourceDataSourceRequest++
  }
  if (
    targetDataSourceId.value &&
    !savedDataSources.value.some(
      (item) => item.id === targetDataSourceId.value && item.kind === 'dm',
    )
  ) {
    targetDataSourceId.value = null
    targetSelectedConfigKey = ''
    targetDataSourceRequest++
  }
}

async function refreshDataSources() {
  const requestId = ++dataSourceListRequest
  dataSourceLoading.value = true
  dataSourceError.value = ''
  try {
    const result = await listDataSources()
    if (pageDisposed || requestId !== dataSourceListRequest) return
    savedDataSources.value = result.datasources
    pruneDataSourceSelections()
  } catch (error) {
    if (pageDisposed || requestId !== dataSourceListRequest) return
    dataSourceError.value = errorText(error)
  } finally {
    if (!pageDisposed && requestId === dataSourceListRequest) {
      dataSourceLoading.value = false
    }
  }
}

async function onSelectSourceDataSource(id: string | null) {
  sourceDataSourceId.value = id
  sourceDataSourceRequest++
  sourceSelectedConfigKey = ''
  if (!id) return
  const requestId = sourceDataSourceRequest
  try {
    const detail = await getDataSource(id)
    if (
      pageDisposed ||
      requestId !== sourceDataSourceRequest ||
      sourceDataSourceId.value !== id
    ) {
      return
    }
    if (detail.kind !== 'pg') {
      message.warning('数据源类型已变化，请刷新列表后重新选择')
      sourceDataSourceId.value = null
      sourceSelectedConfigKey = ''
      return
    }
    sourceSelectedConfigKey = connectionConfigKey(detail.config)
    applyConnectionConfig(source, detail.config)
  } catch (error) {
    if (
      pageDisposed ||
      requestId !== sourceDataSourceRequest ||
      sourceDataSourceId.value !== id
    ) {
      return
    }
    message.error(errorText(error))
    sourceDataSourceId.value = null
    sourceSelectedConfigKey = ''
  }
}

async function onSelectTargetDataSource(id: string | null) {
  targetDataSourceId.value = id
  targetDataSourceRequest++
  targetSelectedConfigKey = ''
  if (!id) return
  const requestId = targetDataSourceRequest
  try {
    const detail = await getDataSource(id)
    if (
      pageDisposed ||
      requestId !== targetDataSourceRequest ||
      targetDataSourceId.value !== id
    ) {
      return
    }
    if (detail.kind !== 'dm') {
      message.warning('数据源类型已变化，请刷新列表后重新选择')
      targetDataSourceId.value = null
      targetSelectedConfigKey = ''
      return
    }
    targetSelectedConfigKey = connectionConfigKey(detail.config)
    applyConnectionConfig(target, detail.config)
  } catch (error) {
    if (
      pageDisposed ||
      requestId !== targetDataSourceRequest ||
      targetDataSourceId.value !== id
    ) {
      return
    }
    message.error(errorText(error))
    targetDataSourceId.value = null
    targetSelectedConfigKey = ''
  }
}

function resetSourceData() {
  schemas.value = []
  sourceSchema.value = null
  tableNames.value = []
  selectedTables.value = []
  tablesLoaded.value = false
  schemaError.value = ''
  tableError.value = ''
}

function invalidateSourceRequests() {
  sourceEpoch++
  sourceTestRequest++
  schemaRequest++
  tableRequest++
  sourceTesting.value = false
  schemaLoading.value = false
  tableLoading.value = false
  sourceTest.value = null
  resetSourceData()
}

async function onTestSource() {
  const validationError = validateConnection(source, true)
  if (validationError) {
    sourceTest.value = { ok: false, message: validationError }
    return
  }
  const requestId = ++sourceTestRequest
  const epoch = sourceEpoch
  const config = toConfig(source)
  const key = connectionKey(source)
  sourceTesting.value = true
  sourceTest.value = null
  try {
    const result = await testConnection('pg', config)
    if (
      requestId !== sourceTestRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source)
    ) {
      return
    }
    sourceTest.value = result
    if (result.ok) {
      await onLoadSchemas()
    }
  } catch (error) {
    if (
      requestId !== sourceTestRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source)
    ) {
      return
    }
    sourceTest.value = { ok: false, message: errorText(error) }
  } finally {
    if (requestId === sourceTestRequest) {
      sourceTesting.value = false
    }
  }
}

async function onTestTarget() {
  const validationError = validateConnection(target, false)
  if (validationError) {
    targetTest.value = { ok: false, message: validationError }
    return
  }
  const requestId = ++targetTestRequest
  const config = toConfig(target)
  const key = connectionKey(target)
  targetTesting.value = true
  targetTest.value = null
  try {
    const result = await testConnection('dm', config)
    if (requestId !== targetTestRequest || key !== connectionKey(target)) {
      return
    }
    targetTest.value = result
  } catch (error) {
    if (requestId !== targetTestRequest || key !== connectionKey(target)) {
      return
    }
    targetTest.value = { ok: false, message: errorText(error) }
  } finally {
    if (requestId === targetTestRequest) {
      targetTesting.value = false
    }
  }
}

async function onLoadSchemas() {
  const validationError = validateConnection(source, true)
  if (validationError) {
    schemaError.value = validationError
    return
  }
  const config = toConfig(source)
  const key = connectionKey(source)
  const epoch = sourceEpoch
  const requestId = ++schemaRequest
  tableRequest++
  tableLoading.value = false
  resetSourceData()
  schemaLoading.value = true
  try {
    const result = await loadSchemas(config)
    if (
      requestId !== schemaRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source)
    ) {
      return
    }
    schemas.value = result.schemas
    if (result.schemas.length === 1) {
      sourceSchema.value = result.schemas[0]
      await loadSourceTables(result.schemas[0], config, epoch, key)
    }
  } catch (error) {
    if (
      requestId !== schemaRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source)
    ) {
      return
    }
    schemaError.value = errorText(error)
  } finally {
    if (requestId === schemaRequest) {
      schemaLoading.value = false
    }
  }
}

async function onSchemaChange(value: string | null) {
  sourceSchema.value = value
  tableRequest++
  tableLoading.value = false
  tableNames.value = []
  selectedTables.value = []
  tablesLoaded.value = false
  tableError.value = ''
  if (value) {
    await loadSourceTables(value, toConfig(source), sourceEpoch, connectionKey(source))
  }
}

async function loadSourceTables(
  schema: string,
  config: ConnectionConfig,
  epoch: number,
  key: string,
) {
  const requestId = ++tableRequest
  tableLoading.value = true
  tableError.value = ''
  tableNames.value = []
  selectedTables.value = []
  tablesLoaded.value = false
  try {
    const result = await loadTables(config, schema)
    if (
      requestId !== tableRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source) ||
      sourceSchema.value !== schema
    ) {
      return
    }
    tableNames.value = result.tables
    tablesLoaded.value = true
  } catch (error) {
    if (
      requestId !== tableRequest ||
      epoch !== sourceEpoch ||
      key !== connectionKey(source) ||
      sourceSchema.value !== schema
    ) {
      return
    }
    tableError.value = errorText(error)
  } finally {
    if (requestId === tableRequest) {
      tableLoading.value = false
    }
  }
}

async function onCreate() {
  if (!canSubmit.value || !sourceSchema.value) {
    message.warning('请先选择源 schema 和至少一张表')
    return
  }
  const sourceError = validateConnection(source, true)
  if (sourceError) {
    message.error('源连接：' + sourceError)
    return
  }
  const targetError = validateConnection(target, false)
  if (targetError) {
    message.error('目标连接：' + targetError)
    return
  }
  if (!targetSchema.value.trim()) {
    message.warning('请填写已存在的目标 schema')
    return
  }

  creating.value = true
  try {
    const task = await createTask({
      source: toConfig(source),
      target: toConfig(target),
      sourceSchema: sourceSchema.value,
      targetSchema: targetSchema.value.trim(),
      tables: [...selectedTables.value],
      uppercaseTableNames: uppercaseTableNames.value,
      uppercaseColumnNames: uppercaseColumnNames.value,
    })
    message.success('迁移任务已创建')
    await router.push({ name: 'tasks', query: { id: task.id } })
  } catch (error) {
    message.error(errorText(error))
  } finally {
    creating.value = false
  }
}

// 连接参数变化后旧 schema/表列表不再可信，立即清空，避免误用旧选择。
watch(
  () => [source.host, source.port, source.database, source.user, source.password],
  () => {
    if (sourceDataSourceId.value && connectionKey(source) !== sourceSelectedConfigKey) {
      sourceDataSourceId.value = null
      sourceSelectedConfigKey = ''
    }
    sourceDataSourceRequest++
    invalidateSourceRequests()
  },
)
watch(
  () => [target.host, target.port, target.database, target.user, target.password],
  () => {
    if (targetDataSourceId.value && connectionKey(target) !== targetSelectedConfigKey) {
      targetDataSourceId.value = null
      targetSelectedConfigKey = ''
    }
    targetDataSourceRequest++
    targetTestRequest++
    targetTesting.value = false
    targetTest.value = null
  },
)

onActivated(() => {
  pageDisposed = false
  void refreshDataSources()
})

onUnmounted(() => {
  pageDisposed = true
  dataSourceListRequest++
  sourceDataSourceRequest++
  targetDataSourceRequest++
})
</script>

<style scoped>
.connection-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--ui-space-4);
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--ui-space-4);
}

.datasource-picker-label {
  margin-bottom: var(--ui-space-1);
}

.datasource-picker {
  display: flex;
  flex-wrap: wrap;
  gap: var(--ui-space-3);
  align-items: center;
  margin-bottom: var(--ui-space-4);
}

.datasource-select {
  flex: 1;
  min-width: 180px;
}

.span-2 {
  grid-column: 1 / -1;
}

.connection-actions {
  flex-wrap: wrap;
  gap: var(--ui-space-3);
  margin-top: var(--ui-space-4);
}

.schema-form {
  display: grid;
  gap: var(--ui-space-4);
}

.test-alert {
  margin-top: var(--ui-space-3);
}

.table-hint,
.field-help {
  margin: var(--ui-space-2) 0 0;
}

.table-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--ui-space-3);
}

.scope-list {
  margin: 0;
  padding-left: 18px;
  color: var(--ui-text-secondary);
  font-size: var(--ui-font-size-desc);
  line-height: 1.8;
}

.migration-settings {
  display: flex;
  flex-wrap: wrap;
  gap: var(--ui-space-4);
}

@media (max-width: 900px) {
  .connection-grid,
  .form-grid {
    grid-template-columns: 1fr;
  }

  .span-2 {
    grid-column: auto;
  }
}
</style>
