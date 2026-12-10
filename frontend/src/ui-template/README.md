# 前端 UI 样式规范模板

来源：`gdb2pg` Web 管理端（Vue 3 + TypeScript + Naive UI + Vite）。
目标：新工程直接复用同一套视觉语言，不重新发明按钮、表格和间距。

## 1. 设计原则

- **单一组件库**：只使用 Naive UI，不引入第二套 UI 框架。
- **默认值优先**：能用组件 props 解决的，不写 CSS；只覆盖品牌色、圆角和少量布局。
- **小尺寸、高密度**：管理端默认 `size="small"`，保证表格和表单在 1080p 下一屏的信息量。
- **样式分三层**：设计令牌（`styles/tokens.css`）→ 全局工具类（`styles/base.css`）→ 页面 scoped 样式。
- **不写魔法值**：颜色、字号、圆角、间距统一引用 CSS 变量；页面内只保留布局尺寸。

## 2. 目录结构

```text
ui-template/
├─ styles/
│  ├─ tokens.css          # 设计令牌（颜色/字体/间距/圆角/布局）
│  └─ base.css            # 重置 + 全局布局工具类（已 @import tokens.css）
├─ theme.ts               # Naive UI themeOverrides
├─ components/
│  ├─ AppShell.vue        # 顶部栏 + 侧边菜单 + 内容区
│  ├─ PageHeader.vue      # 页面标题/描述/返回/操作区
│  ├─ StatusTag.vue       # 状态标签（由外部传入状态映射）
│  └─ types.ts
├─ examples/
│  ├─ AppExample.vue      # 应用根组件示例
│  └─ ListPageExample.vue # 标准列表页示例
└─ index.ts               # 统一导出
```

## 3. 快速接入

### 3.1 安装依赖

```bash
npm i vue vue-router naive-ui
npm i -D vite @vitejs/plugin-vue typescript vue-tsc
```

### 3.2 拷入工程

把整个 `ui-template/` 拷到新工程的 `src/ui-template/`。

### 3.3 入口引入样式

```ts
// src/main.ts
import { createApp } from 'vue'
import App from './App.vue'
import router from './router'
import './ui-template/styles/base.css'

createApp(App).use(router).mount('#app')
```

### 3.4 应用根组件

```vue
<!-- src/App.vue -->
<template>
  <NConfigProvider :theme-overrides="uiThemeOverrides">
    <NGlobalStyle />
    <NMessageProvider>
      <NNotificationProvider>
        <NDialogProvider>
          <AppShell
            title="管理台"
            :menu-options="menuOptions"
            :active-key="activeKey"
            @select="onSelect"
          >
            <RouterView />
          </AppShell>
        </NDialogProvider>
      </NNotificationProvider>
    </NMessageProvider>
  </NConfigProvider>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import {
  NConfigProvider,
  NDialogProvider,
  NGlobalStyle,
  NMessageProvider,
  NNotificationProvider,
  type MenuOption,
} from 'naive-ui'
import { AppShell, uiThemeOverrides } from './ui-template'

const route = useRoute()
const router = useRouter()

const menuOptions: MenuOption[] = [
  { label: '任务管理', key: 'tasks' },
  { label: '数据源管理', key: 'datasources' },
]

const activeKey = computed(() =>
  route.path.startsWith('/datasources') ? 'datasources' : 'tasks',
)

function onSelect(key: string) {
  void router.push({ name: key })
}
</script>
```

> 由后端静态托管时建议使用 `createWebHashHistory()`，避免额外的 rewrite 配置。

## 4. 设计令牌

`styles/tokens.css` 是唯一色值/间距来源，业务页面不要直接写十六进制颜色。

### 4.1 颜色

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `--ui-color-primary` | `#1668dc` | 主操作、链接、选中态 |
| `--ui-color-primary-hover` | `#2f7de1` | 主色悬停 |
| `--ui-color-primary-pressed` | `#0f58c2` | 主色按下 |
| `--ui-color-primary-soft` | `#f5f8ff` | 主色浅底（拖拽区悬停等） |
| `--ui-text-primary` | `#333639` | 正文 |
| `--ui-text-secondary` | `#777` | 页面描述、次要说明 |
| `--ui-text-muted` | `#888` | 弱化信息、表格占位 |
| `--ui-text-soft` | `#555` | 表单辅助文字 |
| `--ui-color-warning-text` | `#c77b00` | 纯文本警告 |
| `--ui-color-error-text` | `#d03050` | 纯文本错误 |
| `--ui-border-color` | `#efeff5` | 分隔线、侧栏边框 |
| `--ui-border-color-strong` | `#c8c9cc` | 上传拖拽区虚线 |
| `--ui-bg-soft` | `#fafafa` | 操作条、浅灰底 |
| `--ui-log-bg` | `#1e1e1e` | 日志面板背景 |
| `--ui-log-text` | `#d6d6d6` | 日志正文 |
| `--ui-log-muted` | `#8b949e` | 日志时间戳 |

`theme.ts` 中的 `primaryColor` 系列必须与上表保持同步。

### 4.2 字体

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `--ui-font-family` | `system-ui, -apple-system, PingFang SC ...` | 界面正文 |
| `--ui-font-family-mono` | `ui-monospace, SFMono-Regular ...` | 路径、ID、日志 |
| `--ui-font-size-title` | `18px`（字重 600） | 页面标题、品牌名 |
| `--ui-font-size-base` | `14px` | 组件默认字号 |
| `--ui-font-size-desc` | `13px` | 页面描述 |
| `--ui-font-size-muted` | `12px` | 辅助信息、表格次要列 |

正文最小字号为 `12px`，不要更小。

### 4.3 间距

只使用以下梯度：`4 / 8 / 12 / 16 / 20 / 24 / 32`。

常用组合：

- 页面内边距：`16px 20px 32px`
- 卡片/分组纵向间距：`16px`
- 按钮、筛选控件横向间距：`8px`
- 页头与内容间距：`16px`
- 移动端页面内边距：`14px 12px 24px`

### 4.4 圆角

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `--ui-radius-sm` | `4px` | 按钮、输入框（Naive `borderRadius`） |
| `--ui-radius-md` | `6px` | 卡片、弹窗、日志面板、操作条 |

### 4.5 布局

| 变量 | 值 | 用途 |
| --- | --- | --- |
| `--ui-header-height` | `52px` | 顶部栏 |
| `--ui-sider-width` | `180px` | 侧边栏展开 |
| `--ui-sider-collapsed-width` | `48px` | 侧边栏收起 |

## 5. 布局规范

整体结构：

```text
┌──────────────────────────────────────────┐
│ 顶部栏 52px：品牌 + 说明标签 + 右侧操作   │
├──────────┬───────────────────────────────┤
│ 侧边栏   │ 内容区（独立滚动）             │
│ 180/48px │  .page                        │
└──────────┴───────────────────────────────┘
```

- 顶部栏高度固定 `52px`，不随页面滚动。
- 侧边栏展开 `180px`、收起 `48px`；宽度小于 `760px` 时默认收起。
- 内容区自行滚动，页面使用 `.page` 控制内边距。
- 页面标题统一走 `PageHeader`，不要在卡片里再放一级标题。

### 断点

| 断点 | 行为 |
| --- | --- |
| `760px` | 侧边栏收起；页面内边距缩小；隐藏品牌副标题/头部标签；筛选控件占满整行；分页左对齐 |
| `900px` | 两列表单栅格降为单列 |
| `640px` | 路径选择行（输入框 + 按钮）允许换行 |

## 6. 页面模板

### 6.1 列表页

```text
.page
├─ PageHeader（标题 + 描述 + 主操作按钮）
└─ .stack
   ├─ NCard size="small" → .filter-bar
   └─ NCard size="small" → NDataTable + .pager
```

约定：

- 筛选区单独一张卡片，查询/重置按钮放右侧（`.filter-actions { margin-left: auto }`）。
- 表格卡片不写 `title`，页面标题只出现一次。
- 表格操作列固定在右侧，按钮使用 `size="small" quaternary`。
- 删除等危险操作放在操作列最后。

完整示例见 `examples/ListPageExample.vue`。

### 6.2 表单页

```text
.page
├─ PageHeader（返回 + 标题 + 描述 + 预览/保存）
└─ NCard size="small"
   ├─ 基础 NForm（max-width: 560px）
   └─ 动态表单分组（两列栅格，gap: 16px）
```

约定：

- 页面级主操作（保存、预览）放在 `PageHeader` 的 `#actions`。
- 弹窗内表单 `label-width="132"`；页面内基础表单 `label-width="110"`。
- 文本输入最大宽度 `420px`，不要占满超宽屏幕。
- 字段帮助文字使用 `.muted.field-help`，跟在控件下方。
- 两列表单在 `900px` 以下降为单列。

### 6.3 详情页

```text
.page
├─ PageHeader（返回 + 标题 + 状态/时间 meta）
├─ .detail-actions（浅灰操作条）
└─ .stack
   ├─ NCard（状态、进度、错误提示）
   ├─ NCard（结果表格）
   └─ NCard（日志面板）
```

约定：

- 状态使用 `StatusTag`，其他分类标签使用 `NTag size="small" :bordered="false"`。
- 进度条使用 `NProgress type="line" :show-indicator="false"`，上方用 `.progress-meta` 展示文字。
- 日志面板使用 `.log-box` / `.log-viewer`，深色底、等宽字体、自动滚到底部。
- 轮询状态在卡片头部用 `.muted` 标明「实时刷新中 / 已停止刷新」。

## 7. Naive UI 组件约定

| 场景 | 约定 |
| --- | --- |
| 卡片 | `NCard size="small"`；表格卡片不加 `title` |
| 表格 | `size="small" :bordered="false"`；窄屏溢出时设置 `:scroll-x` |
| 表格操作列 | 固定右侧；按钮 `size="small" quaternary`；主操作 `type="primary"`，危险操作 `type="error"` |
| 页面按钮 | 默认 `size="small"`；页头主操作加 `type="primary"` |
| 标签 | `NTag size="small" :bordered="false"`；状态色只用 `success/warning/error/info/primary` |
| 弹窗 | `NModal preset="card"`；宽度 `min(600px, calc(100vw - 24px))`；footer 用 `.dialog-footer` 右对齐 |
| 表单 | `NForm label-placement="left"`；页面 `110`，弹窗 `132` |
| 反馈 | 操作结果用 `useMessage()`；删除确认用 `useDialog().warning()`；连接检测结果用 `NAlert :bordered="false"` |
| 加载 | 页面级用 `NSpin`，表格用 `:loading`，按钮用 `:loading` |
| 空态 | 使用 `NEmpty`，不要自己画空状态 |

不要给 Naive 组件手写按钮高度、边框、阴影；需要调整时优先用组件 props。

## 8. CSS 约定

### 全局工具类

| 类名 | 用途 |
| --- | --- |
| `.page` | 页面内边距 |
| `.page-header` / `.page-title` / `.page-desc` / `.page-back` | 页头结构 |
| `.stack` | 纵向卡片间距 `16px` |
| `.toolbar` | 横向按钮组 |
| `.spacer` | 弹性占位 |
| `.filter-bar` / `.filter-fields` / `.filter-actions` | 列表筛选栏 |
| `.table-actions` | 表格操作列按钮组 |
| `.pager` | 分页右对齐 |
| `.detail-actions` / `.action-label` | 详情页操作条 |
| `.progress-meta` / `.card-header` | 两端对齐的卡片头部 |
| `.dialog-footer` / `.modal-actions` | 弹窗底部右对齐 |
| `.mono` / `.muted` | 等宽字体 / 弱化文字 |
| `.log-box` / `.log-viewer` / `.log-line` | 日志面板 |

### 页面 scoped 样式

- 只写当前页面独有的布局，例如栅格、特殊宽度、拖拽区。
- 颜色、字号、圆角必须引用 `tokens.css` 变量。
- 需要覆盖 Naive 内联宽度时，仅在移动端使用 `!important`，并集中写在页面底部。
- 不新增全局类；确实通用时，先补进 `base.css` 并同步本文档。

命名建议：`xxx-bar`、`xxx-fields`、`xxx-actions`、`xxx-meta`、`xxx-grid`。

## 9. 新页面检查清单

- [ ] 页面外层是 `.page`，标题走 `PageHeader`
- [ ] 卡片统一 `NCard size="small"`
- [ ] 表格 `bordered=false`、`size="small"`，操作列固定右侧
- [ ] 弹窗宽度使用 `min(Npx, calc(100vw - 24px))`
- [ ] 颜色/间距/圆角引用 CSS 变量
- [ ] 补齐 `760px` 断点下的筛选区、分页行为
- [ ] 有加载态、空态、错误态
- [ ] 语法检查通过：`npx vue-tsc --noEmit`

## 10. 与当前工程的关系

- 当前工程 `frontend/src/styles/main.css` 与 `frontend/src/App.vue` 中的主题覆盖是本模板的来源。
- 模板目录不在 Vite 构建入口内，不参与现有工程构建。
- 本模板不改变现有页面行为，只抽取可复用部分。
- 修改全局令牌或工具类时，请同步 `frontend/src/styles/main.css` 与本模板，避免两套规则漂移。
