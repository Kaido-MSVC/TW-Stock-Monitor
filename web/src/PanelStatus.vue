<script setup lang="ts">
import { VAlert } from 'vuetify/components/VAlert'

defineProps<{ tone?: 'info' | 'warning' | 'error' | 'success' }>()
</script>

<template>
  <VAlert class="panel-status" :color="tone ?? 'info'" :role="tone === 'error' ? 'alert' : 'status'">
    <slot />
  </VAlert>
</template>
