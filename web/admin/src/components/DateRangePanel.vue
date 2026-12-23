<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { ElButton } from 'element-plus'
import {
  ArrowLeft,
  ArrowRight,
  Calendar,
  DArrowLeft,
  DArrowRight,
} from '@element-plus/icons-vue'
import {
  addDays,
  dayCount,
  monthGrid,
  monthStart,
  presetRange,
  presets,
  rangeError,
  type DateRange,
  type Preset,
} from '../lib/date-range'

const props = defineProps<{
  initial: DateRange | null
  today: string
  label: string
  maxDays?: number
  minDate?: string
  maxDate?: string
}>()
defineEmits<{ apply: [range: DateRange]; clear: []; cancel: [] }>()
const panel = ref<HTMLElement>()
const draft = ref<DateRange>(props.initial ? [...props.initial] : ['', ''])
const field = ref<0 | 1>(0)
const cursor = ref(draft.value[0] || props.today)
const month = computed(() => monthStart(cursor.value))
const days = computed(() => monthGrid(month.value))
const options = computed(() =>
  presets.map(([key, title]) => ({
    key,
    title,
    dates: presetRange(key, props.today),
  })),
)
function validation(range: DateRange) {
  return (
    rangeError(range, props.maxDays) ||
    (range.some(disabled) ? '日期超出可选范围' : '')
  )
}
const error = computed(() => validation(draft.value))
const count = computed(() => (error.value ? 0 : dayCount(draft.value)))
onMounted(() => {
  panel.value
    ?.querySelector<HTMLButtonElement>('.date-presets button:not(:disabled)')
    ?.focus({ preventScroll: true })
})
function selectField(index: 0 | 1) {
  field.value = index
  cursor.value = draft.value[index] || draft.value[0] || props.today
}
function pickPreset(key: Preset) {
  draft.value = presetRange(key, props.today)
  selectField(0)
}
function pick(date: string) {
  if (disabled(date)) return
  if (field.value === 0 || !draft.value[0] || date < draft.value[0]) {
    draft.value = [date, '']
    field.value = 1
  } else {
    draft.value = [draft.value[0], date]
    field.value = 0
  }
  cursor.value = date
}
function disabled(date: string) {
  return (
    date < (props.minDate || '1000-01-01') ||
    date > (props.maxDate || '9999-12-30')
  )
}
function monthTarget(amount: number) {
  const first = monthStart(month.value, amount)
  if (props.minDate && first.slice(0, 7) === props.minDate.slice(0, 7))
    return props.minDate
  return first
}
function step(amount: number) {
  const date = monthTarget(amount)
  if (!disabled(date)) cursor.value = date
}
async function move(event: KeyboardEvent, date: string) {
  const offset: Record<string, number> = {
    ArrowRight: 1,
    ArrowLeft: -1,
    ArrowUp: -7,
    ArrowDown: 7,
  }
  if (!Object.hasOwn(offset, event.key)) return
  event.preventDefault()
  const next = addDays(date, offset[event.key])
  if (disabled(next)) return
  cursor.value = next
  await nextTick()
  panel.value
    ?.querySelector<HTMLButtonElement>('.calendar-days [tabindex="0"]')
    ?.focus()
}
function cycle(event: KeyboardEvent) {
  const buttons = panel.value?.querySelectorAll<HTMLButtonElement>(
    'button:not(:disabled):not([tabindex="-1"])',
  )
  if (!buttons?.length) return
  const first = buttons[0],
    last = buttons[buttons.length - 1]
  if (
    (event.shiftKey && event.target === first) ||
    (!event.shiftKey && event.target === last)
  ) {
    event.preventDefault()
    const next = event.shiftKey ? last : first
    next.focus()
  }
}
</script>
<template>
  <div
    ref="panel"
    class="date-panel"
    role="group"
    :aria-label="label"
    @keydown.esc.stop.prevent="$emit('cancel')"
    @keydown.tab="cycle"
  >
    <div class="date-heading">
      <strong>{{ label }}</strong>
      <slot name="reset" :select="pickPreset"
        ><ElButton link type="primary" @click="$emit('clear')"
          >清空</ElButton
        ></slot
      >
    </div>
    <div class="date-body">
      <div class="date-presets">
        <button
          type="button"
          v-for="item in options"
          :key="item.key"
          :aria-pressed="
            item.dates[0] === draft[0] && item.dates[1] === draft[1]
          "
          :disabled="!!validation(item.dates)"
          @click="pickPreset(item.key)"
        >
          {{ item.title }}
        </button>
      </div>
      <div class="date-fields">
        <button
          v-for="(name, index) in ['开始日期', '结束日期'] as const"
          type="button"
          :key="name"
          :aria-pressed="field === index"
          @click="selectField(index === 0 ? 0 : 1)"
        >
          <span>{{ name }}</span
          ><b>{{ draft[index] || '请选择' }}<Calendar class="small-icon" /></b>
        </button>
      </div>
      <div class="calendar-head">
        <button
          type="button"
          aria-label="上一年"
          @click="step(-12)"
          :disabled="disabled(monthTarget(-12))"
        >
          <DArrowLeft class="small-icon" />
        </button>
        <button
          type="button"
          aria-label="上个月"
          @click="step(-1)"
          :disabled="disabled(monthTarget(-1))"
        >
          <ArrowLeft class="small-icon" />
        </button>
        <strong aria-live="polite"
          >{{ month.slice(0, 4) }} 年 {{ Number(month.slice(5, 7)) }} 月</strong
        >
        <button
          type="button"
          aria-label="下个月"
          @click="step(1)"
          :disabled="disabled(monthTarget(1))"
        >
          <ArrowRight class="small-icon" />
        </button>
        <button
          type="button"
          aria-label="下一年"
          @click="step(12)"
          :disabled="disabled(monthTarget(12))"
        >
          <DArrowRight class="small-icon" />
        </button>
      </div>
      <div class="calendar-days" role="group" aria-label="选择日期">
        <span v-for="week in '一二三四五六日'" :key="week">{{ week }}</span>
        <button
          v-for="date in days"
          type="button"
          :key="date"
          :aria-label="date"
          :aria-current="date === today ? 'date' : undefined"
          :aria-pressed="draft.includes(date)"
          :disabled="disabled(date)"
          :tabindex="date === cursor ? 0 : -1"
          @keydown="move($event, date)"
          @click="pick(date)"
          :class="{
            adjacent: date.slice(0, 7) !== month.slice(0, 7),
            'in-range': date > draft[0] && date < draft[1],
          }"
        >
          {{ Number(date.slice(-2)) }}
        </button>
      </div>
      <p>
        <slot name="hint">近 7 天和近 30 天均截至昨天，按本地日期计算。</slot>
      </p>
    </div>
    <div class="date-footer">
      <span aria-live="polite" :class="{ 'is-error': error && draft[1] }">{{
        error || '共 ' + count + ' 天'
      }}</span>
      <ElButton @click="$emit('cancel')">取消</ElButton>
      <ElButton
        type="primary"
        :disabled="!!error"
        @click="$emit('apply', [...draft])"
        >确定</ElButton
      >
    </div>
  </div>
</template>
<style scoped>
.date-panel {
  display: flex;
  flex-direction: column;
  max-height: calc(100dvh - 26px);
  font-size: var(--ui-control-size);
  color: var(--ui-ink);
}
.date-heading,
.date-footer,
.calendar-head,
.date-fields b {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.date-heading,
.date-footer {
  padding: 12px 15px;
  flex: none;
}
.date-heading {
  border-bottom: 1px solid var(--ui-edge);
  font-size: 14px;
}
.date-body {
  padding: 12px 15px;
  overflow: auto;
  overscroll-behavior: contain;
}
.date-footer {
  border-top: 1px solid var(--ui-edge);
  gap: 8px;
}
.date-footer > span {
  font-size: 12px;
  color: var(--ui-muted);
  margin-right: auto;
}
.date-footer .is-error {
  color: var(--ui-danger);
}
.date-footer .el-button + .el-button {
  margin: 0;
}
.date-footer .el-button {
  height: var(--ui-compact-height);
  min-width: 64px;
}
.date-body button {
  background: var(--ui-surface);
  padding: 0;
  color: inherit;
  border: 0;
  border-radius: var(--ui-small-radius);
}
.date-presets,
.date-fields,
.calendar-days {
  display: grid;
  gap: 8px;
}
.date-presets {
  grid-template-columns: repeat(3, 1fr);
}
.date-presets button,
.date-fields b {
  border: 1px solid var(--ui-input-edge);
  height: 32px;
  font-weight: 500;
}
.date-presets button:hover:not(:disabled),
.date-fields button:hover b,
.date-presets button[aria-pressed='true'],
.date-fields button[aria-pressed='true'] b {
  background: var(--ui-selected);
  border-color: var(--ui-accent-edge);
  color: var(--ui-accent);
}
.date-fields {
  grid-template-columns: 1fr 1fr;
  margin: 12px 0 8px;
}
.date-fields button {
  text-align: left;
}
.date-fields span,
.date-body p {
  color: var(--ui-muted);
  font-size: 12px;
}
.date-fields b {
  padding: 0 9px;
  margin-top: 5px;
  border-radius: var(--ui-small-radius);
}
.date-fields svg {
  color: var(--ui-quiet);
}
.calendar-head strong {
  flex: 1;
  text-align: center;
  font-weight: 600;
}
.calendar-head button {
  display: grid;
  place-items: center;
  width: 28px;
  height: 30px;
  color: var(--ui-muted);
}
.calendar-days {
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 2px 0;
}
.calendar-days span {
  line-height: 25px;
  text-align: center;
  font-size: 12px;
  color: var(--ui-quiet);
}
.calendar-days button {
  height: 30px;
}
.calendar-days button.adjacent {
  color: var(--ui-quiet);
}
.calendar-days button[aria-current='date'] {
  color: var(--ui-accent);
  font-weight: 700;
}
.calendar-days button.in-range {
  background: var(--ui-selected);
  border-radius: 0;
  color: var(--ui-accent);
}
.calendar-days button[aria-pressed='true'] {
  background: var(--ui-accent);
  color: var(--ui-surface);
}
.calendar-days button:not([aria-pressed='true']):hover:not(:disabled),
.calendar-head button:hover:not(:disabled) {
  background: var(--ui-selected);
  color: var(--ui-accent);
}
.calendar-days button:focus-visible,
.calendar-head button:focus-visible {
  outline-offset: -2px;
}
.date-body p {
  margin: 9px 0 0;
  font-size: 11px;
}
@media (max-width: 360px) {
  .date-body {
    padding: 10px;
  }
  .date-fields b {
    font-size: 12px;
    padding: 0 6px;
  }
  .date-heading,
  .date-footer {
    padding: 10px;
  }
}
</style>
