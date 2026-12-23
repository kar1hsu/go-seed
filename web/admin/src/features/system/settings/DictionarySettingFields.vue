<script setup lang="ts">
import ErrorNotice from '../../../components/ErrorNotice.vue'
import { watch } from 'vue'
import { ElButton, ElFormItem, ElOption, ElSelect } from 'element-plus'
import { useDictionaryOptions } from './use-dictionary-options'

const code = defineModel<string>('code', { required: true })
const value = defineModel<string>('value', { required: true })
const emit = defineEmits<{ ready: [boolean]; change: [] }>()
const {
  dictionaries,
  options,
  ready,
  loading,
  error,
  more,
  load,
  changeDictionary,
} = useDictionaryOptions(code, value, () => emit('change'))
watch(ready, (flag) => emit('ready', flag), { immediate: true })
</script>

<template>
  <ElFormItem label="关联字典" required>
    <ElSelect
      v-model="code"
      filterable
      aria-label="关联字典"
      placeholder="请选择字典"
      :loading="loading && !dictionaries.length"
      no-data-text="暂无启用的字典"
      @change="changeDictionary"
    >
      <ElOption
        v-for="item in dictionaries"
        :key="item.code"
        :value="item.code"
        :label="`${item.name}（${item.code}）`"
      />
      <template v-if="more" #footer>
        <ElButton link type="primary" :loading="loading" @click="load(true)"
          >加载更多字典</ElButton
        >
      </template>
    </ElSelect>
    <div v-if="!loading && !error && !dictionaries.length" class="field-hint">
      请先在字典管理中添加并启用字典。
    </div>
  </ElFormItem>
  <ElFormItem label="配置值" required>
    <ElSelect
      v-model="value"
      :disabled="!code || loading || !!error"
      :loading="loading && !!code"
      filterable
      aria-label="配置值"
      :placeholder="code ? '请选择字典项' : '请先选择字典'"
      no-data-text="暂无启用的字典项"
      @change="emit('change')"
    >
      <ElOption
        v-for="item in options"
        :key="item.value"
        :value="item.value"
        :label="`${item.label}（${item.value}）`"
      />
    </ElSelect>
    <ErrorNotice v-if="error" :error="error">
      <ElButton link type="primary" @click="load()">重试</ElButton>
    </ErrorNotice>
    <div v-else-if="code && !loading && !options.length" class="field-hint">
      此字典暂无启用的字典项，请更换字典或先启用选项。
    </div>
  </ElFormItem>
</template>
