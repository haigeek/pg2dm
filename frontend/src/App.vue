<template>
  <NConfigProvider :theme-overrides="uiThemeOverrides">
    <NGlobalStyle />
    <NMessageProvider>
      <NNotificationProvider>
        <NDialogProvider>
          <AppShell
            title="PG 迁移 DM"
            :menu-options="menuOptions"
            :active-key="activeKey"
            @select="onSelect"
          >
            <RouterView v-slot="{ Component }">
              <KeepAlive include="NewMigration">
                <component :is="Component" />
              </KeepAlive>
            </RouterView>
          </AppShell>
        </NDialogProvider>
      </NNotificationProvider>
    </NMessageProvider>
  </NConfigProvider>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import {
  NConfigProvider,
  NDialogProvider,
  NGlobalStyle,
  NMessageProvider,
  NNotificationProvider,
  type MenuOption,
} from 'naive-ui'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { AppShell, uiThemeOverrides } from './ui-template'

const route = useRoute()
const router = useRouter()

const menuOptions: MenuOption[] = [
  { label: '数据源管理', key: 'datasources' },
  { label: '新建迁移', key: 'new' },
  { label: '迁移任务', key: 'tasks' },
]

const activeKey = computed(() => {
  if (route.name === 'tasks') return 'tasks'
  if (route.name === 'datasources') return 'datasources'
  return 'new'
})

function onSelect(key: string) {
  void router.push({ name: key })
}
</script>
