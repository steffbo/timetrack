<template>
  <div class="timeline">
    <div class="bar">
      <template v-for="(b, i) in blocks" :key="i">
        <div v-if="i > 0" class="gap" :style="span(blocks[i - 1]!.e, b.s)"></div>
        <div class="work" :class="{ running: b.running }" :style="span(b.s, b.e)">
          <template v-if="(b.e - b.s) / (range.hi - range.lo) >= 0.25">{{ toHHMM(b.s) }}–{{ b.running ? '…' : toHHMM(b.e) }}</template>
        </div>
      </template>
      <div v-if="now !== undefined" class="now" :style="{ left: pct(now) }"></div>
    </div>
    <div class="ticks">
      <span v-for="h in ticks" :key="h" :style="{ left: pct(h * 60) }">{{ h }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { fitRange, toHHMM, type Block } from '@/utils/dayTimeline'

// Read-only timeline of one day.
const props = defineProps<{ blocks: Block[]; now?: number }>()

const range = computed(() => fitRange(props.blocks))
const pct = (m: number) => `${((m - range.value.lo) / (range.value.hi - range.value.lo)) * 100}%`
const span = (s: number, e: number) => ({
  left: pct(s),
  width: `${((e - s) / (range.value.hi - range.value.lo)) * 100}%`,
})
const ticks = computed(() => {
  const out: number[] = []
  for (let h = Math.ceil(range.value.lo / 120) * 2; h * 60 <= range.value.hi; h += 2) out.push(h)
  return out
})
</script>

<style scoped>
.bar {
  position: relative;
  height: 40px;
  border-radius: var(--tt-radius-sm);
  background: var(--tt-bg-light);
}
.work {
  position: absolute;
  top: 4px;
  bottom: 4px;
  border-radius: 6px;
  background: linear-gradient(135deg, var(--tt-emerald-from), var(--tt-emerald-to));
  color: #fff;
  font-size: 0.7rem;
  font-weight: 600;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  white-space: nowrap;
}
.work.running {
  background: repeating-linear-gradient(90deg, var(--tt-emerald-from) 0 10px, #34d399 10px 20px);
}
.gap {
  position: absolute;
  top: 10px;
  bottom: 10px;
  border: 1.5px dashed #94a3b8;
  border-radius: 6px;
}
.now {
  position: absolute;
  top: -3px;
  bottom: -3px;
  width: 2px;
  background: #ef4444;
}
.ticks {
  position: relative;
  height: 16px;
  font-size: 0.7rem;
  color: var(--tt-text-secondary);
}
.ticks span {
  position: absolute;
  transform: translateX(-50%);
}
</style>
