<script setup lang="ts">
import { ElInput, ElSelect, ElOption } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import FilterForm from './FilterForm.vue'
import type { Query } from '../lib/list-query'

defineProps<{
  filters:
    | { keyword: string; enabled: Query['enabled'] }
    | { keyword: string; status: string }
  states?: { value: string; label: string }[]
  placeholder: string
  loading: boolean
}>()
defineEmits<{ search: []; reset: [] }>()
const enabledOptions = [
  { value: 'all', label: '全部' },
  { value: 'enabled', label: '启用' },
  { value: 'disabled', label: '停用' },
] as const
</script>

<template>
  <FilterForm
    class="filter-panel management-filters"
    :loading="loading"
    @search="$emit('search')"
    @reset="$emit('reset')"
  >
    <div
      v-if="'enabled' in filters"
      class="filter-options"
      role="group"
      aria-label="状态"
    >
      <label v-for="option in enabledOptions" :key="option.value">
        <input
          v-model="filters.enabled"
          class="visually-hidden"
          type="radio"
          name="enabled"
          :value="option.value"
          @change="$emit('search')"
        />
        <span>{{ option.label }}</span>
      </label>
    </div>
    <ElSelect
      v-else
      v-model="filters.status"
      :empty-values="[null, undefined]"
      aria-label="状态"
      @change="$emit('search')"
    >
      <ElOption label="全部状态" value="" />
      <ElOption
        v-for="state in states"
        :key="state.value"
        :label="state.label"
        :value="state.value"
      />
    </ElSelect>
    <ElInput
      v-model="filters.keyword"
      class="filter-keyword"
      :prefix-icon="Search"
      :placeholder="placeholder"
      aria-label="关键词"
      maxlength="64"
      clearable
      @clear="$emit('search')"
    />
    <template v-if="$slots.advanced" #advanced
      ><slot name="advanced"
    /></template>
    <template v-if="$slots.active" #active><slot name="active" /></template>
  </FilterForm>
</template>
