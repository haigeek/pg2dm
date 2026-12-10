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
import AppShell from '../components/AppShell.vue'
import { uiThemeOverrides } from '../theme'

const route = useRoute()
const router = useRouter()

const menuOptions: MenuOption[] = [
  { label: '任务管理', key: 'tasks' },
  { label: '数据源管理', key: 'datasources' },
]

const activeKey = computed(() => {
  if (route.path.startsWith('/datasources')) return 'datasources'
  return 'tasks'
})

function onSelect(key: string) {
  void router.push({ name: key })
}
</script>
