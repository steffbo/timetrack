// Pure logic for the day timeline editor: a day is a sorted list of work blocks,
// a break is the gap between two blocks. Times are minutes since local midnight.
// All operations return a new array and keep every block >= MIN_BLOCK and every gap >= MIN_GAP.

export interface Block {
  /** Existing time entry id; undefined for blocks created in the editor. */
  id?: number
  s: number
  e: number
  /** Legacy break stored inside the entry; shown read-only and kept on save. */
  breakMinutes: number
  /** Running entry of today; its end is "now" and cannot be moved. */
  running?: boolean
}

export interface Range {
  lo: number
  hi: number
}

export const MIN_BLOCK = 15
export const MIN_GAP = 5
export const DAY_END = 24 * 60

export const floorTo = (m: number, step = 5) => Math.floor(m / step) * step
export const roundTo = (m: number, step: number) => Math.round(m / step) * step

export const toMinutes = (hhmm: string) => {
  const [h, m] = hhmm.split(':').map(Number)
  return (h ?? 0) * 60 + (m ?? 0)
}
export const toHHMM = (m: number) =>
  `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`

const copy = (blocks: Block[]) => blocks.map(b => ({ ...b }))

export interface Totals {
  start: number
  end: number
  /** Work minutes: block lengths minus legacy in-entry breaks. */
  net: number
  /** Gaps between blocks plus legacy in-entry breaks. */
  pause: number
}
export function totals(blocks: Block[]): Totals | null {
  if (!blocks.length) return null
  const start = blocks[0]!.s
  const end = blocks[blocks.length - 1]!.e
  const net = blocks.reduce((a, b) => a + b.e - b.s - b.breakMinutes, 0)
  return { start, end, net, pause: end - start - net }
}

/**
 * Splits the block that contains `at` with a break of `len` minutes starting at `at`.
 * With `exact` the break must fit as given; otherwise it is pulled back inside the block.
 * Returns null when no break fits. The first part keeps id and legacy break.
 */
export function addBreak(blocks: Block[], at: number, len: number, exact = false):
  { blocks: Block[]; gap: number } | null {
  const i = blocks.findIndex(b => at > b.s && at < b.e)
  if (i < 0) return null
  const b = blocks[i]!
  let s = at
  let e = at + len
  if (!exact && e > b.e - MIN_GAP) {
    e = b.e - MIN_GAP
    s = Math.max(b.s + MIN_GAP, e - len)
  }
  if (s <= b.s || e >= b.e || e - s < MIN_GAP) return null
  const out = copy(blocks)
  const second: Block = { s: e, e: b.e, breakMinutes: 0, running: b.running }
  out[i] = { ...b, e: s, running: false }
  out.splice(i + 1, 0, second)
  return { blocks: out, gap: i + 1 }
}

/** Gap `i` lies between block i-1 and block i. Removing it merges both blocks. */
export function removeGap(blocks: Block[], i: number): Block[] {
  const out = copy(blocks)
  const a = out[i - 1]!
  const b = out[i]!
  out[i - 1] = { ...a, e: b.e, breakMinutes: a.breakMinutes + b.breakMinutes, running: b.running }
  out.splice(i, 1)
  return out
}

export function removeBlock(blocks: Block[], i: number): Block[] {
  const out = copy(blocks)
  out.splice(i, 1)
  return out
}

function bounds(blocks: Block[], i: number, range: Range) {
  return {
    lo: i > 0 ? blocks[i - 1]!.e + MIN_GAP : range.lo,
    hi: i < blocks.length - 1 ? blocks[i + 1]!.s - MIN_GAP : range.hi,
  }
}

export function moveBlock(blocks: Block[], i: number, delta: number, range: Range): Block[] {
  const b = blocks[i]!
  if (b.running) return blocks
  const { lo, hi } = bounds(blocks, i, range)
  const d = Math.max(lo - b.s, Math.min(hi - b.e, delta))
  const out = copy(blocks)
  out[i] = { ...b, s: b.s + d, e: b.e + d }
  return out
}

export function resizeBlock(blocks: Block[], i: number, edge: 'start' | 'end', delta: number, range: Range):
  Block[] {
  const b = blocks[i]!
  const { lo, hi } = bounds(blocks, i, range)
  const minLen = Math.max(MIN_BLOCK, b.breakMinutes + MIN_GAP)
  const out = copy(blocks)
  if (edge === 'start') out[i] = { ...b, s: Math.max(lo, Math.min(b.e - minLen, b.s + delta)) }
  else if (!b.running) out[i] = { ...b, e: Math.min(hi, Math.max(b.s + minLen, b.e + delta)) }
  return out
}

/** Moves gap i (keeps its length). */
export function moveGap(blocks: Block[], i: number, delta: number): Block[] {
  const a = blocks[i - 1]!
  const b = blocks[i]!
  const minA = Math.max(MIN_GAP, a.breakMinutes + MIN_GAP)
  const minB = Math.max(MIN_GAP, b.breakMinutes + MIN_GAP)
  const d = Math.max(a.s + minA - a.e, Math.min(b.e - minB - b.s, delta))
  const out = copy(blocks)
  out[i - 1] = { ...a, e: a.e + d }
  out[i] = { ...b, s: b.s + d }
  return out
}

/** Makes gap i longer or shorter at its end. */
export function resizeGap(blocks: Block[], i: number, delta: number): Block[] {
  const a = blocks[i - 1]!
  const b = blocks[i]!
  const minB = Math.max(MIN_GAP, b.breakMinutes + MIN_GAP)
  const out = copy(blocks)
  out[i] = { ...b, s: Math.max(a.e + MIN_GAP, Math.min(b.e - minB, b.s + delta)) }
  return out
}

/** Visible range: whole hours, at least 07–18, grown by an hour when a block comes within 30 min of an edge. */
export function fitRange(blocks: Block[], range?: Range): Range {
  let lo = range?.lo ?? 7 * 60
  let hi = range?.hi ?? 18 * 60
  if (!blocks.length) return { lo, hi }
  if (!range) {
    lo = Math.min(lo, Math.floor((blocks[0]!.s - 60) / 60) * 60)
    hi = Math.max(hi, Math.ceil((blocks[blocks.length - 1]!.e + 60) / 60) * 60)
  }
  while (blocks[0]!.s - lo < 30 && lo > 0) lo -= 60
  while (hi - blocks[blocks.length - 1]!.e < 30 && hi < DAY_END) hi += 60
  return { lo: Math.max(0, lo), hi: Math.min(DAY_END, hi) }
}

// ---- conversion from/to API entries (local time, like the rest of the app) ----

export interface EntryLike {
  id?: number
  clockIn: string
  clockOut?: string | null
  breakMinutes?: number
}
export interface DayBlockLike {
  id?: number
  clockIn: string
  clockOut?: string
  breakMinutes?: number
  notes?: string
}

export const minutesOfDay = (d: Date) => d.getHours() * 60 + d.getMinutes()

/** ISO timestamp for `minutes` after local midnight of `date` (YYYY-MM-DD). */
export function localIso(date: string, minutes: number): string {
  const [y, mo, d] = date.split('-').map(Number)
  return new Date(y!, mo! - 1, d!, 0, minutes, 0, 0).toISOString()
}

/** Sorted blocks of a day. An open entry becomes a running block that ends at `now` (floored, at least 5 min). */
export function entriesToBlocks(entries: EntryLike[], now: number): Block[] {
  return [...entries]
    .sort((a, b) => new Date(a.clockIn).getTime() - new Date(b.clockIn).getTime())
    .map(e => {
      const s = minutesOfDay(new Date(e.clockIn))
      const running = !e.clockOut
      const end = running ? Math.max(floorTo(now), s + MIN_GAP) : minutesOfDay(new Date(e.clockOut!))
      return { id: e.id, s, e: end, breakMinutes: e.breakMinutes ?? 0, running }
    })
}

/** The day's note: the first non-empty note of the day's entries, and the entry holding it. */
export function dayNote(entries: { id?: number; notes?: string | null }[]): DayNote {
  const e = entries.find(x => x.notes && x.notes.trim())
  return { text: e?.notes ?? '', fromId: e?.id }
}

export interface DayNote {
  text: string
  /** Entry that held the note when the dialog opened. */
  fromId?: number
}

/**
 * Builds the request body. Without `note`, notes are not sent and the backend keeps them.
 * With `note`, the first block carries it and the entry that held the old note is cleared.
 */
export function blocksToRequest(date: string, blocks: Block[], note?: DayNote): DayBlockLike[] {
  return blocks.map((b, i) => {
    const out: DayBlockLike = {
      id: b.id,
      clockIn: localIso(date, b.s),
      clockOut: b.running ? undefined : localIso(date, b.e),
      breakMinutes: b.breakMinutes,
    }
    if (note && i === 0) out.notes = note.text.trim()
    else if (note && note.fromId !== undefined && b.id === note.fromId) out.notes = ''
    return out
  })
}

/** Checks the invariants the backend also enforces. Returns an error key or null. */
export function validate(blocks: Block[]): string | null {
  for (let i = 0; i < blocks.length; i++) {
    const b = blocks[i]!
    if (b.e <= b.s) return 'endBeforeStart'
    if (b.running && i !== blocks.length - 1) return 'runningNotLast'
    if (i > 0 && b.s < blocks[i - 1]!.e) return 'overlap'
    if (b.s < 0 || b.e > DAY_END) return 'outsideDay'
  }
  return null
}
