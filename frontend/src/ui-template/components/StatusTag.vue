<template>
  <NTag :type="current.type" size="small" :bordered="false">{{ current.label }}</NTag>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { NTag } from 'naive-ui'
import type { StatusMeta } from './types'

const props = defineProps<{
  status: string
  map: Record<string, StatusMeta>
}>()

const current = computed(() => {
  const meta = props.map[props.status]
  return {
    label: meta?.label ?? props.status,
    type: meta?.type ?? 'default',
  }
})
</script>
