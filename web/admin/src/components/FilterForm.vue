<script setup lang="ts">
import { ref, useId } from 'vue'
import { ElButton } from 'element-plus'
import { ArrowDown, ArrowUp, RefreshLeft } from '@element-plus/icons-vue'

defineProps<{ loading: boolean }>()
const emit = defineEmits<{ search: []; reset: []; collapse: [] }>()
const advancedId = useId()
const expanded = ref(false)
function toggle() {
  expanded.value = !expanded.value
  if (!expanded.value) emit('collapse')
}
function reset() {
  expanded.value = false
  emit('reset')
}
</script>

<template>
  <form @submit.prevent="emit('search')" @reset.prevent="reset">
    <slot />
    <div class="filter-actions">
      <ElButton type="primary" native-type="submit" :loading="loading"
        >查询</ElButton
      >
      <ElButton text :icon="RefreshLeft" native-type="reset">重置</ElButton>
      <ElButton
        v-if="$slots.advanced"
        text
        :aria-controls="advancedId"
        :aria-expanded="expanded"
        :icon="expanded ? ArrowUp : ArrowDown"
        @click="toggle"
        >{{ expanded ? '收起筛选' : '高级筛选' }}</ElButton
      >
    </div>
    <div
      v-if="$slots.advanced"
      v-show="expanded"
      :id="advancedId"
      class="advanced-filters"
    >
      <slot name="advanced" />
    </div>
    <slot name="active" />
  </form>
</template>

<style scoped>
.advanced-filters {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  width: 100%;
}
.filter-actions {
  flex-wrap: wrap;
}
</style>
