<template>
  <NLayout position="absolute" class="shell">
    <NLayoutHeader bordered class="shell-header">
      <div class="brand" @click="emit('brand-click')">
        <slot name="brand">
          <span class="brand-name">{{ title }}</span>
        </slot>
      </div>
      <slot name="header-extra" />
      <div class="spacer"></div>
      <slot name="header-right" />
    </NLayoutHeader>

    <NLayout has-sider class="shell-body">
      <NLayoutSider
        collapse-mode="width"
        :collapsed-width="collapsedWidth"
        :width="siderWidth"
        :collapsed="collapsed"
        show-trigger
        class="shell-sider"
        @collapse="collapsed = true"
        @expand="collapsed = false"
      >
        <NMenu
          :value="activeKey"
          :options="menuOptions"
          :collapsed="collapsed"
          :collapsed-width="collapsedWidth"
          :collapsed-icon-size="18"
          @update:value="onMenuSelect"
        />
      </NLayoutSider>

      <NLayoutContent class="shell-content" :native-scrollbar="false">
        <slot />
      </NLayoutContent>
    </NLayout>
  </NLayout>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import {
  NLayout,
  NLayoutContent,
  NLayoutHeader,
  NLayoutSider,
  NMenu,
  type MenuOption,
} from 'naive-ui'

withDefaults(
  defineProps<{
    title?: string
    menuOptions: MenuOption[]
    activeKey: string
    siderWidth?: number
    collapsedWidth?: number
  }>(),
  {
    title: '',
    siderWidth: 180,
    collapsedWidth: 48,
  },
)

const emit = defineEmits<{
  (e: 'update:activeKey', value: string): void
  (e: 'select', value: string): void
  (e: 'brand-click'): void
}>()

// 窄屏默认收起侧边栏，与页面断点保持一致（760px）。
const collapsed = ref(typeof window !== 'undefined' && window.innerWidth < 760)

function onMenuSelect(key: string) {
  emit('update:activeKey', key)
  emit('select', key)
}
</script>
