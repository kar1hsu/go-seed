import {
  requestFailure,
  type Notice,
} from '../../../components/request-failure'
import { computed, onBeforeUnmount, onMounted, ref, type Ref } from 'vue'
import { settings, type Dictionary, type DictionaryItem } from './api'

export function useDictionaryOptions(
  code: Ref<string>,
  value: Ref<string>,
  changed: () => void,
) {
  const dictionaries = ref<Dictionary[]>([])
  const options = ref<DictionaryItem[]>([])
  const loading = ref(false)
  const error = ref<Notice>('')
  const more = ref(false)
  const pageSize = 100
  let page = 0
  let sequence = 0
  const ready = computed(
    () =>
      !!code.value &&
      !loading.value &&
      !error.value &&
      options.value.some((item) => item.value === value.value),
  )

  async function loadOptions(attempt: number, selectedCode: string) {
    const selected = dictionaries.value.find(
      (item) => item.code === selectedCode,
    )
    if (!selected) {
      if (selectedCode) error.value = '关联字典已不可用，请重新选择'
      return
    }
    const data = await settings.dictionary(selected.id)
    if (attempt !== sequence) return
    if (!data.record.enabled || data.record.code !== selectedCode) {
      error.value = '关联字典已变更，请刷新后重新选择'
      return
    }
    options.value = data.items.filter((item) => item.enabled)
  }

  async function load(nextPage = false) {
    const attempt = ++sequence
    loading.value = true
    error.value = ''
    if (!nextPage) {
      page = 0
      dictionaries.value = []
      options.value = []
    }
    try {
      // Load one page for creation. On edit, find the bound code even on a later page.
      do {
        const data = await settings.dictionaries({
          page: page + 1,
          pageSize,
          enabled: 'enabled',
          keyword: '',
        })
        if (attempt !== sequence) return
        page++
        const existing = new Set(dictionaries.value.map((item) => item.code))
        dictionaries.value.push(
          ...data.items.filter(
            (item) => item.enabled && !existing.has(item.code),
          ),
        )
        more.value = data.items.length > 0 && page * pageSize < data.total
      } while (
        more.value &&
        !nextPage &&
        code.value &&
        !dictionaries.value.some((item) => item.code === code.value)
      )
      if (!nextPage && code.value) await loadOptions(attempt, code.value)
    } catch (cause) {
      if (attempt === sequence) error.value = requestFailure(cause)
    } finally {
      if (attempt === sequence) loading.value = false
    }
  }
  async function changeDictionary(selectedCode: string) {
    const attempt = ++sequence
    value.value = ''
    options.value = []
    error.value = ''
    changed()
    loading.value = true
    try {
      // The parent model updates after the select emits its change event.
      await loadOptions(attempt, selectedCode)
    } catch (cause) {
      if (attempt === sequence) error.value = requestFailure(cause)
    } finally {
      if (attempt === sequence) loading.value = false
    }
  }

  onMounted(() => load())
  onBeforeUnmount(() => {
    sequence++
  })
  return {
    dictionaries,
    options,
    ready,
    loading,
    error,
    more,
    load,
    changeDictionary,
  }
}
