<template>
  <div class="page-header">
    <div>
      <NButton v-if="backText" class="page-back" text type="primary" @click="emit('back')">
        ← {{ backText }}
      </NButton>
      <h1 class="page-title">{{ title }}</h1>
      <p v-if="desc || $slots.desc" class="page-desc">
        <slot name="desc">{{ desc }}</slot>
      </p>
      <slot name="meta" />
    </div>
    <div v-if="$slots.actions" class="toolbar">
      <slot name="actions" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { NButton } from 'naive-ui'

withDefaults(
  defineProps<{
    title: string
    desc?: string
    backText?: string
  }>(),
  {
    desc: '',
    backText: '',
  },
)

const emit = defineEmits<{
  (e: 'back'): void
}>()
</script>
