<script setup lang="ts">
import { ref } from 'vue'
import { ElPopover } from 'element-plus'
import { ArrowDown, Calendar } from '@element-plus/icons-vue'
import { localDate, type DateRange } from '../lib/date-range'
import DateRangePanel from './DateRangePanel.vue'

withDefaults(
  defineProps<{
    label?: string
    placeholder?: string
    maxDays?: number
    pastOnly?: boolean
  }>(),
  { label: '日期范围', placeholder: '选择日期范围' },
)
const value = defineModel<DateRange | null>({ required: true })
const emit = defineEmits<{ change: [range: DateRange | null] }>()
const popover = ref<InstanceType<typeof ElPopover>>()
const trigger = ref<HTMLButtonElement>()
const session = ref(0)
const popperOptions = {
  modifiers: [
    {
      name: 'preventOverflow',
      options: { altAxis: true, tether: false, padding: 12 },
    },
  ],
}
const today = ref(localDate())
function begin() {
  today.value = localDate()
  // Reopening during the closing transition must also discard the old draft.
  session.value++
}
function cancel() {
  popover.value?.hide()
  trigger.value?.focus({ preventScroll: true })
}
function commit(range: DateRange | null) {
  value.value = range
  emit('change', range)
  cancel()
}
</script>
<template>
  <ElPopover
    ref="popover"
    role="dialog"
    trigger="click"
    placement="bottom-start"
    popper-class="date-popover"
    :popper-options="popperOptions"
    :aria-label="label"
    :width="356"
    :show-arrow="false"
    :offset="7"
    :persistent="false"
    @before-enter="begin"
  >
    <template #reference>
      <button
        ref="trigger"
        type="button"
        class="date-trigger"
        :class="{ 'has-value': !!value }"
        :aria-label="label + '，' + (value ? value.join(' 至 ') : placeholder)"
      >
        <Calendar class="small-icon" />
        <span v-if="value">{{ value[0] }} <i>至</i> {{ value[1] }}</span>
        <span v-else>{{ placeholder }}</span>
        <ArrowDown class="small-icon" />
      </button>
    </template>
    <DateRangePanel
      :key="session"
      :initial="value"
      :today="today"
      :label="label"
      :max-days="maxDays"
      :max-date="pastOnly ? today : undefined"
      @cancel="cancel"
      @clear="commit(null)"
      @apply="commit"
    />
  </ElPopover>
</template>
<style scoped>
.date-trigger {
  display: flex;
  width: 100%;
  height: var(--ui-control-height);
  align-items: center;
  justify-content: space-between;
  gap: 9px;
  font-size: var(--ui-control-size);
  white-space: nowrap;
  color: var(--ui-muted);
  background: var(--ui-surface);
  padding: 0 12px;
  border: 1px solid var(--ui-input-edge);
  border-radius: var(--ui-control-radius);
  box-shadow: var(--ui-control-shadow);
}
.date-trigger span {
  flex: 1;
  text-align: left;
  overflow: hidden;
  text-overflow: ellipsis;
}
.date-trigger.has-value span {
  color: var(--ui-ink);
}
.date-trigger i {
  margin: 0 4px;
  font-style: normal;
  color: var(--ui-quiet);
}
.date-trigger:hover {
  border-color: var(--ui-hover-edge);
}
.date-trigger[aria-expanded='true'] {
  border-color: var(--ui-accent-edge);
  box-shadow: var(--ui-focus);
}
</style>
