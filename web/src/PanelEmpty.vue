<script setup lang="ts">
defineProps<{ title?: string }>()
</script>

<template>
  <div class="empty">
    <div class="empty-copy">
      <h2 v-if="title">{{ title }}</h2>
      <p><slot /></p>
    </div>
    <slot name="actions" />
  </div>
</template>
