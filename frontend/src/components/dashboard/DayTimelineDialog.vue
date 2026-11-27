<template>
  <Dialog
    :visible="visible"
    :modal="true"
    :dismissable-mask="true"
    :position="isNarrow ? 'bottom' : 'center'"
    :style="{ width: '95vw', maxWidth: '660px' }"
    :header="title"
    class="day-timeline-dialog"
    @update:visible="v => emit('update:visible', v)"
  >
    <p v-if="roundedHint" class="round-hint">{{ roundedHint }}</p>

    <template v-if="choice">
      <div class="question">{{ t('dayTimeline.breakQuestion') }}</div>
      <div class="choices">
        <button :class="{ on: choice === 'none' }" @click="pick('none')">{{ t('dayTimeline.breakNone') }}</button>
        <button :class="{ on: choice === 'std' }" @click="pick('std')">
          {{ t('dayTimeline.breakStandard') }} {{ toHHMM(STD_START) }}–{{ toHHMM(STD_START + stdLen) }}
        </button>
        <button :class="{ on: choice === 'custom' }" @click="pick('custom')">{{ t('dayTimeline.breakCustom') }}</button>
      </div>
    </template>

    <div
      ref="barEl"
      class="bar"
      @pointerdown="onDown"
    >
      <template v-for="(b, i) in blocks" :key="i">
        <div
          v-if="i > 0"
          class="gap"
          :class="{ on: sel?.t === 'g' && sel.i === i }"
          :data-hit="`g:${i}`"
          :style="span(blocks[i - 1]!.e, b.s)"
        >{{ fits(blocks[i - 1]!.e, b.s, 0.05) ? short(b.s - blocks[i - 1]!.e) : '' }}</div>
        <div
          class="work"
          :class="{ running: b.running, on: sel?.t === 'w' && sel.i === i }"
          :data-hit="`w:${i}:body`"
          :style="span(b.s, b.e)"
        >
          <span class="handle left" :data-hit="`w:${i}:start`"></span>
          <template v-if="fits(b.s, b.e, 0.2)">{{ toHHMM(b.s) }}–{{ b.running ? t('dayTimeline.running') : toHHMM(b.e) }}</template>
          <span v-if="b.breakMinutes && fits(b.s, b.e, 0.3)" class="legacy" :title="t('dayTimeline.legacyBreak')">−{{ b.breakMinutes }}′</span>
          <span v-if="!b.running" class="handle right" :data-hit="`w:${i}:end`"></span>
        </div>
      </template>
    </div>
    <div class="ticks">
      <span v-for="h in ticks" :key="h" :style="{ left: pct(h * 60) }">{{ h % 2 ? '' : h }}</span>
    </div>

    <div v-if="!sel" class="sel none">{{ t('dayTimeline.hint') }}</div>
    <div v-else-if="sel.t === 'g'" class="sel">
      <span class="lbl">{{ t('dayTimeline.break') }} {{ toHHMM(blocks[sel.i - 1]!.e) }}–{{ toHHMM(blocks[sel.i]!.s) }} · {{ dur(blocks[sel.i]!.s - blocks[sel.i - 1]!.e) }}</span>
      <span class="grp">{{ t('dayTimeline.duration') }}
        <button @click="edit(resizeGap(blocks, sel.i, -15))">−</button><button @click="edit(resizeGap(blocks, sel.i, 15))">+</button></span>
      <span class="grp">{{ t('dayTimeline.move') }}
        <button @click="edit(moveGap(blocks, sel.i, -15))">‹</button><button @click="edit(moveGap(blocks, sel.i, 15))">›</button></span>
      <Button size="small" outlined severity="secondary" icon="pi pi-trash" :label="t('dayTimeline.removeBreak')" @click="removeSelected" />
    </div>
    <div v-else class="sel">
      <span class="lbl">{{ t('dayTimeline.work') }} {{ toHHMM(selBlock!.s) }}–{{ selBlock!.running ? t('dayTimeline.running') : toHHMM(selBlock!.e) }} · {{ dur(selBlock!.e - selBlock!.s) }}</span>
      <span class="grp">{{ t('dayTimeline.start') }}
        <button @click="edit(resizeBlock(blocks, sel.i, 'start', -5, range))">−</button><button @click="edit(resizeBlock(blocks, sel.i, 'start', 5, range))">+</button></span>
      <span v-if="!selBlock!.running" class="grp">{{ t('dayTimeline.end') }}
        <button @click="edit(resizeBlock(blocks, sel.i, 'end', -5, range))">−</button><button @click="edit(resizeBlock(blocks, sel.i, 'end', 5, range))">+</button></span>
      <Button size="small" outlined severity="secondary" icon="pi pi-trash" :label="t('dayTimeline.removeBlock')" @click="removeSelected" />
    </div>

    <Textarea
      v-if="noteOpen"
      v-model="noteText"
      class="note"
      rows="2"
      auto-resize
      :placeholder="t('dayTimeline.notePlaceholder')"
    />

    <template #footer>
      <div class="footer">
        <div v-if="sum" class="sum">
          <span class="range">{{ toHHMM(sum.start) }} – {{ last?.running ? t('dayTimeline.running') : toHHMM(sum.end) }}</span>
          <span class="det">
            {{ t('dayTimeline.work') }} <b>{{ dur(sum.net) }}</b> · {{ t('dayTimeline.break') }} {{ dur(sum.pause) }}
            <template v-if="target > 0">
              · <span :class="sum.net >= target ? 'pos' : 'neg'">{{ signed(sum.net - target) }} {{ t('dayTimeline.toTarget') }}</span>
            </template>
          </span>
        </div>
        <div class="buttons">
          <Button
            class="note-btn"
            icon="pi pi-comment"
            :severity="noteText.trim() ? 'primary' : 'secondary'"
            :outlined="!!noteText.trim()"
            :text="!noteText.trim()"
            :aria-label="t('dayTimeline.note')"
            :title="t('dayTimeline.note')"
            @click="noteOpen = !noteOpen"
          />
          <Button :label="t('cancel')" severity="secondary" @click="emit('update:visible', false)" />
          <Button
            :label="mode === 'finish' ? t('dayTimeline.saveFinish') : t('save')"
            :severity="mode === 'finish' ? 'danger' : 'primary'"
            :loading="saving"
            @click="save"
          />
        </div>
      </div>
    </template>
  </Dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Dialog from 'primevue/dialog'
import Button from 'primevue/button'
import Textarea from 'primevue/textarea'
import { TimeEntriesService, type TimeEntryResponse, type WorkingDayConfig } from '@/api/generated'
import { useErrorHandler } from '@/composables/useErrorHandler'
import {
  addBreak, blocksToRequest, dayNote, entriesToBlocks, fitRange, floorTo, minutesOfDay, moveBlock, moveGap,
  removeBlock, removeGap, resizeBlock, resizeGap, roundTo, toHHMM, toMinutes, totals, validate,
  type Block, type DayNote, type Range,
} from '@/utils/dayTimeline'

/**
 * Edits one day as work blocks on a timeline; gaps between blocks are breaks.
 * finish: close today's running entry (end = now, floored to 5 min)
 * edit:   existing entries of a day
 * new:    empty day, proposal from the weekday's schedule (nothing is stored before Save)
 */
const props = defineProps<{
  visible: boolean
  mode: 'finish' | 'edit' | 'new'
  date: string
  entries: TimeEntryResponse[]
  workingDay: WorkingDayConfig | null
}>()
const emit = defineEmits<{ 'update:visible': [boolean]; saved: [] }>()

const { t, locale } = useI18n()
const { handleError, handleSuccess, handleWarning } = useErrorHandler()

const STD_START = toMinutes('12:00')
type Choice = 'none' | 'std' | 'custom'
type Sel = { t: 'w' | 'g'; i: number }

const blocks = ref<Block[]>([])
const base = ref<Block[]>([])
const range = ref<Range>({ lo: 420, hi: 1080 })
const sel = ref<Sel | null>(null)
const choice = ref<Choice | null>(null)
const nowRaw = ref(0)
const saving = ref(false)
const isNarrow = ref(false)
const note = ref<DayNote>({ text: '' })
const noteText = ref('')
const noteOpen = ref(false)

const scheduleBreak = computed(() => props.workingDay?.breakMinutes ?? 0)
const stdLen = computed(() => scheduleBreak.value > 0 ? scheduleBreak.value : 30)
const target = computed(() => Math.round((props.workingDay?.isWorkingDay ? props.workingDay.hours : 0) * 60))
const sum = computed(() => totals(blocks.value))
const last = computed(() => blocks.value[blocks.value.length - 1])
const selBlock = computed(() => (sel.value?.t === 'w' ? blocks.value[sel.value.i] : undefined))

const title = computed(() => {
  const [y, m, d] = props.date.split('-').map(Number)
  const day = new Date(y!, m! - 1, d!).toLocaleDateString(locale.value, { weekday: 'short', day: 'numeric', month: 'short' })
  if (props.mode === 'finish') return `${t('dayTimeline.finishTitle')} · ${day}`
  if (props.mode === 'new') return `${t('dayTimeline.newTitle')} · ${day}`
  return day
})
const roundedHint = computed(() => {
  if (props.mode !== 'finish' || floorTo(nowRaw.value) === nowRaw.value) return ''
  return t('dayTimeline.rounded', { now: toHHMM(nowRaw.value), end: toHHMM(floorTo(nowRaw.value)) })
})

function init() {
  const now = new Date()
  nowRaw.value = minutesOfDay(now)
  isNarrow.value = window.matchMedia('(max-width: 600px)').matches
  sel.value = null
  note.value = props.mode === 'new' ? { text: '' } : dayNote(props.entries)
  noteText.value = note.value.text
  noteOpen.value = false
  let bs: Block[]
  if (props.mode === 'new') {
    const s = props.workingDay?.startTime ? toMinutes(props.workingDay.startTime) : toMinutes('08:00')
    const e = props.workingDay?.endTime ? toMinutes(props.workingDay.endTime) : toMinutes('16:30')
    bs = [{ s, e: e > s ? e : s + 8 * 60, breakMinutes: 0 }]
  } else {
    bs = entriesToBlocks(props.entries, nowRaw.value)
    if (props.mode === 'finish') bs = bs.map(b => ({ ...b, running: false }))
  }
  base.value = bs
  blocks.value = bs
  range.value = fitRange(bs)
  const single = bs.length === 1 && bs[0]!.breakMinutes === 0
  choice.value = null
  if (props.mode !== 'edit' && single) pick(scheduleBreak.value > 0 ? 'std' : 'none', false)
}
watch(() => props.visible, v => { if (v) init() }, { immediate: true })

function pick(c: Choice, notify = true) {
  choice.value = c
  sel.value = null
  blocks.value = base.value
  if (c === 'std') {
    const r = addBreak(base.value, STD_START, stdLen.value, true)
    if (r) blocks.value = r.blocks
    else if (notify) handleWarning(t('dayTimeline.standardOutside'))
  }
}
function touched() {
  if (choice.value) choice.value = 'custom'
}
function edit(next: Block[]) {
  blocks.value = next
  range.value = fitRange(next, range.value)
  touched()
}
function removeSelected() {
  const s = sel.value
  if (!s) return
  if (s.t === 'g') edit(removeGap(blocks.value, s.i))
  else edit(removeBlock(blocks.value, s.i))
  sel.value = null
}

// ---- drawing ----
const pct = (m: number) => `${((m - range.value.lo) / (range.value.hi - range.value.lo)) * 100}%`
const span = (s: number, e: number) => ({ left: pct(s), width: `${((e - s) / (range.value.hi - range.value.lo)) * 100}%` })
const ticks = computed(() => {
  const out: number[] = []
  for (let h = Math.ceil(range.value.lo / 60); h * 60 <= range.value.hi; h++) out.push(h)
  return out
})
const dur = (m: number) => {
  const a = Math.abs(Math.round(m))
  return a < 60 ? `${a} min` : `${Math.floor(a / 60)}h ${String(a % 60).padStart(2, '0')}m`
}
// Labels only where the bar has room; the selection panel shows the exact times anyway.
// The bar is about 600 px wide on desktop and 330 px on phones.
const fits = (s: number, e: number, share: number) =>
  (e - s) / (range.value.hi - range.value.lo) >= (isNarrow.value ? share : share / 1.8)
const short = (m: number) => (m < 60 ? `${m}′` : dur(m))
const signed = (m: number) => `${m >= 0 ? '+' : '−'}${dur(m)}`

// ---- pointer: drag moves blocks/breaks or resizes edges; a click in a block adds a break ----
const barEl = ref<HTMLElement | null>(null)
let drag: { x0: number; mpp: number; left: number; snap: Block[]; hit: string[] | null; moved: boolean } | null = null

function onDown(ev: PointerEvent) {
  const el = barEl.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const hit = (ev.target as HTMLElement).closest('[data-hit]') as HTMLElement | null
  drag = {
    x0: ev.clientX, mpp: (range.value.hi - range.value.lo) / r.width, left: r.left,
    snap: blocks.value, hit: hit ? hit.dataset.hit!.split(':') : null, moved: false,
  }
  el.setPointerCapture(ev.pointerId)
  el.addEventListener('pointermove', onMove)
  el.addEventListener('pointerup', onUp, { once: true })
  el.addEventListener('pointercancel', onUp, { once: true })
  ev.preventDefault()
}
function onMove(ev: PointerEvent) {
  if (!drag?.hit) return
  const dx = ev.clientX - drag.x0
  if (!drag.moved && Math.abs(dx) < 5) return
  drag.moved = true
  const d = roundTo(dx * drag.mpp, 5)
  const [kind, idx, part] = drag.hit
  const i = Number(idx)
  if (kind === 'g') {
    blocks.value = moveGap(drag.snap, i, d)
    sel.value = { t: 'g', i }
  } else {
    blocks.value = part === 'body' ? moveBlock(drag.snap, i, d, range.value)
      : resizeBlock(drag.snap, i, part as 'start' | 'end', d, range.value)
    sel.value = { t: 'w', i }
  }
  touched()
}
function onUp(ev: PointerEvent) {
  const el = barEl.value
  el?.removeEventListener('pointermove', onMove)
  const dg = drag
  drag = null
  if (!dg) return
  if (dg.moved) {
    range.value = fitRange(blocks.value, range.value)
    return
  }
  if (!dg.hit) { sel.value = null; return }
  const [kind, idx, part] = dg.hit
  const i = Number(idx)
  if (kind === 'g') sel.value = { t: 'g', i }
  else if (part !== 'body') sel.value = { t: 'w', i }
  else {
    const at = roundTo(range.value.lo + (ev.clientX - dg.left) * dg.mpp, 15)
    const r = addBreak(blocks.value, at, 30)
    if (r) { edit(r.blocks); sel.value = { t: 'g', i: r.gap } }
    else { sel.value = { t: 'w', i }; handleWarning(t('dayTimeline.tooShort')) }
  }
}

// ---- save ----
async function save() {
  const err = validate(blocks.value)
  if (err) { handleWarning(t('dayTimeline.invalid')); return }
  saving.value = true
  try {
    // Notes are only sent when changed, so notes on other entries of the day stay untouched.
    const changed = noteText.value.trim() !== note.value.text.trim()
    const req = blocksToRequest(props.date, blocks.value, changed ? { ...note.value, text: noteText.value } : undefined)
    await TimeEntriesService.replaceDayEntries(props.date, { blocks: req })
    handleSuccess(props.mode === 'finish' && sum.value
      ? t('dayTimeline.finished', { end: toHHMM(sum.value.end), work: dur(sum.value.net) })
      : t('dayTimeline.saved'))
    emit('update:visible', false)
    emit('saved')
  } catch (error) {
    handleError(error, t('dayTimeline.saveError'))
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.round-hint {
  margin: 0 0 0.75rem;
  font-size: 0.8rem;
  color: var(--p-text-muted-color);
}
.question {
  font-weight: 600;
  margin-bottom: 0.5rem;
}
.choices {
  display: flex;
  border: 1px solid var(--p-content-border-color);
  border-radius: 10px;
  overflow: hidden;
  margin-bottom: 1rem;
}
.choices button {
  flex: 1;
  padding: 0.55rem 0.4rem;
  border: 0;
  border-left: 1px solid var(--p-content-border-color);
  background: none;
  color: inherit;
  font: inherit;
  font-size: 0.875rem;
  cursor: pointer;
}
.choices button:first-child {
  border-left: 0;
}
.choices button.on {
  background: var(--tt-emerald-from);
  color: #fff;
  font-weight: 600;
}
.bar {
  position: relative;
  height: 60px;
  border-radius: 8px;
  background: var(--tt-bg-light);
  border: 1px solid var(--p-content-border-color);
  user-select: none;
  -webkit-user-select: none;
  touch-action: none;
}
.work {
  position: absolute;
  top: 4px;
  bottom: 4px;
  border-radius: 6px;
  background: linear-gradient(135deg, var(--tt-emerald-from), var(--tt-emerald-to));
  color: #fff;
  font-size: 0.75rem;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  overflow: hidden;
  white-space: nowrap;
  cursor: grab;
}
.work.running {
  background: repeating-linear-gradient(90deg, var(--tt-emerald-from) 0 10px, #34d399 10px 20px);
}
.work.on {
  outline: 3px solid #f59e0b;
  outline-offset: 1px;
  z-index: 2;
}
.legacy {
  font-weight: 500;
  opacity: 0.85;
}
.handle {
  position: absolute;
  top: 0;
  bottom: 0;
  width: 12px;
  cursor: ew-resize;
  display: flex;
  align-items: center;
  justify-content: center;
}
.handle::after {
  content: '';
  width: 3px;
  height: 22px;
  border-radius: 2px;
  background: rgba(255, 255, 255, 0.6);
}
.handle.left {
  left: 0;
}
.handle.right {
  right: 0;
}
.gap {
  position: absolute;
  top: 4px;
  bottom: 4px;
  border: 1.5px dashed #94a3b8;
  border-radius: 6px;
  background: var(--p-card-background);
  color: var(--p-text-muted-color);
  font-size: 0.7rem;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  white-space: nowrap;
  cursor: grab;
}
.gap.on {
  border: 2px solid #f59e0b;
  background: repeating-linear-gradient(135deg, rgba(245, 158, 11, 0.18) 0 6px, transparent 6px 12px), var(--p-card-background);
  color: #b45309;
  font-weight: 700;
  z-index: 2;
}
.ticks {
  position: relative;
  height: 18px;
  font-size: 0.7rem;
  color: var(--p-text-muted-color);
  margin-top: 2px;
}
.ticks span {
  position: absolute;
  transform: translateX(-50%);
}
.sel {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-wrap: wrap;
  margin-top: 0.75rem;
  padding: 0.6rem;
  border-radius: 10px;
  background: rgba(245, 158, 11, 0.15);
  min-height: 54px;
}
.sel.none {
  background: var(--tt-bg-light);
  color: var(--p-text-muted-color);
  font-size: 0.8rem;
}
.sel .lbl {
  font-weight: 700;
  color: #b45309;
  margin-right: auto;
}
.sel .grp {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 0.75rem;
  color: var(--p-text-muted-color);
}
.sel .grp button {
  width: 34px;
  height: 32px;
  border-radius: 8px;
  background: var(--p-card-background);
  border: 1px solid var(--p-content-border-color);
  color: inherit;
  font-weight: 700;
  cursor: pointer;
}
.footer {
  display: flex;
  gap: 0.75rem;
  align-items: center;
  flex-wrap: wrap;
  width: 100%;
}
.sum {
  margin-right: auto;
  display: flex;
  flex-direction: column;
  text-align: left;
}
.sum .range {
  font-size: 1.2rem;
  font-weight: 700;
}
.sum .det {
  font-size: 0.8rem;
  color: var(--p-text-muted-color);
}
.pos {
  color: var(--tt-emerald-to);
}
.neg {
  color: #dc2626;
}
.buttons {
  display: flex;
  gap: 0.5rem;
  margin-left: auto;
}
.note {
  width: 100%;
  margin-top: 0.75rem;
}
@media (max-width: 600px) {
  .sum,
  .buttons {
    width: 100%;
  }
  .buttons :deep(.p-button) {
    flex: 1;
  }
  .buttons :deep(.p-button.note-btn) {
    flex: 0 0 auto;
  }
}
</style>
