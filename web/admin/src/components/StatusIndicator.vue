<script setup lang="ts">
withDefaults(defineProps<{ enabled: boolean; active?: boolean }>(), {
  active: true,
})
</script>

<template>
  <span
    class="status-text"
    :class="{
      'is-success': enabled && active !== false,
      'is-pending': enabled && active === false,
    }"
    >{{ !enabled ? '停用' : active === false ? '未生效' : '启用' }}</span
  >
</template>
