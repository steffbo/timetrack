import { describe, expect, it } from 'vitest'
import {
  addBreak, blocksToRequest, dayNote, entriesToBlocks, fitRange, floorTo, localIso, moveBlock, moveGap, removeBlock, removeGap, resizeBlock, resizeGap,
  toHHMM, toMinutes, totals, validate, type Block,
} from './dayTimeline'

const m = toMinutes
const block = (s: string, e: string, extra: Partial<Block> = {}): Block => ({ s: m(s), e: m(e), breakMinutes: 0, ...extra })
const show = (bs: Block[]) => bs.map(b => `${toHHMM(b.s)}-${toHHMM(b.e)}`).join(' ')
const range = { lo: m('07:00'), hi: m('18:00') }

describe('time helpers', () => {
  it('floors to 5 minutes', () => {
    expect(toHHMM(floorTo(m('08:04')))).toBe('08:00')
    expect(toHHMM(floorTo(m('16:55')))).toBe('16:55')
    expect(toHHMM(floorTo(m('16:59')))).toBe('16:55')
  })
})

describe('totals', () => {
  it('counts gaps and legacy breaks as pause', () => {
    const t = totals([block('08:00', '12:00', { breakMinutes: 15 }), block('12:30', '16:00')])!
    expect(t.net).toBe(7 * 60 + 15)
    expect(t.pause).toBe(45)
    expect(toHHMM(t.start)).toBe('08:00')
    expect(toHHMM(t.end)).toBe('16:00')
  })
  it('is null for an empty day', () => expect(totals([])).toBeNull())
})

describe('addBreak', () => {
  it('splits a block at the given time and keeps id and legacy break on the first part', () => {
    const r = addBreak([block('08:00', '16:30', { id: 7, breakMinutes: 30 })], m('12:00'), 30, true)!
    expect(show(r.blocks)).toBe('08:00-12:00 12:30-16:30')
    expect(r.blocks[0]).toMatchObject({ id: 7, breakMinutes: 30 })
    expect(r.blocks[1]!.id).toBeUndefined()
    expect(r.blocks[1]!.breakMinutes).toBe(0)
    expect(r.gap).toBe(1)
  })
  it('keeps a running block running on the second part', () => {
    const r = addBreak([block('08:00', '14:00', { running: true })], m('12:00'), 30)!
    expect(r.blocks[0]!.running).toBe(false)
    expect(r.blocks[1]!.running).toBe(true)
  })
  it('pulls a click near the end back inside the block', () => {
    const r = addBreak([block('08:00', '12:00')], m('11:45'), 30)!
    expect(show(r.blocks)).toBe('08:00-11:25 11:55-12:00')
  })
  it('rejects an exact break that does not fit, and clicks outside blocks', () => {
    expect(addBreak([block('08:00', '12:00')], m('12:00'), 30, true)).toBeNull()
    expect(addBreak([block('13:00', '16:00')], m('12:00'), 30, true)).toBeNull()
    expect(addBreak([block('08:00', '08:10')], m('08:05'), 30)).toBeNull()
  })
})

describe('removing', () => {
  it('merges the blocks around a removed gap and adds legacy breaks', () => {
    const out = removeGap([block('08:00', '12:00', { id: 1, breakMinutes: 10 }), block('12:30', '16:00', { id: 2, breakMinutes: 5 })], 1)
    expect(show(out)).toBe('08:00-16:00')
    expect(out[0]).toMatchObject({ id: 1, breakMinutes: 15 })
  })
  it('removes a block', () => {
    expect(show(removeBlock([block('08:00', '12:00'), block('13:00', '14:00')], 0))).toBe('13:00-14:00')
  })
})

describe('moving and resizing', () => {
  const day = () => [block('08:00', '12:00'), block('12:30', '16:00')]
  it('moves a block but not past its neighbour or the visible range', () => {
    expect(show(moveBlock(day(), 0, 20, range))).toBe('08:20-12:20 12:30-16:00')
    expect(show(moveBlock(day(), 0, 60, range))).toBe('08:25-12:25 12:30-16:00')
    expect(show(moveBlock(day(), 0, -300, range))).toBe('07:00-11:00 12:30-16:00')
    expect(show(moveBlock(day(), 1, 600, range))).toBe('08:00-12:00 14:30-18:00')
  })
  it('does not move a running block', () => {
    const bs = [block('08:00', '14:00', { running: true })]
    expect(moveBlock(bs, 0, 30, range)).toBe(bs)
  })
  it('resizes edges within limits; a running end stays', () => {
    expect(show(resizeBlock(day(), 0, 'start', -30, range))).toBe('07:30-12:00 12:30-16:00')
    expect(show(resizeBlock(day(), 0, 'end', 60, range))).toBe('08:00-12:25 12:30-16:00')
    expect(show(resizeBlock(day(), 1, 'start', 600, range))).toBe('08:00-12:00 15:45-16:00')
    const run = [block('08:00', '14:00', { running: true })]
    expect(show(resizeBlock(run, 0, 'end', -60, range))).toBe('08:00-14:00')
  })
  it('keeps a block longer than its legacy break', () => {
    const out = resizeBlock([block('08:00', '12:00', { breakMinutes: 30 })], 0, 'end', -600, range)
    expect(show(out)).toBe('08:00-08:35')
  })
  it('moves and resizes a gap', () => {
    expect(show(moveGap(day(), 1, -60))).toBe('08:00-11:00 11:30-16:00')
    expect(show(moveGap(day(), 1, 600))).toBe('08:00-15:25 15:55-16:00')
    expect(show(resizeGap(day(), 1, 15))).toBe('08:00-12:00 12:45-16:00')
    expect(show(resizeGap(day(), 1, -60))).toBe('08:00-12:00 12:05-16:00')
  })
})

describe('fitRange', () => {
  it('starts at 07-18 and wraps the day with an hour of margin', () => {
    expect(fitRange([block('08:00', '16:00')])).toEqual(range)
    expect(fitRange([block('05:30', '19:10')])).toEqual({ lo: m('04:00'), hi: m('21:00') })
  })
  it('grows a given range when a block reaches its edge', () => {
    expect(fitRange([block('07:10', '16:00')], range)).toEqual({ lo: m('06:00'), hi: m('18:00') })
    expect(fitRange([block('00:10', '23:50')], { lo: 60, hi: 23 * 60 })).toEqual({ lo: 0, hi: 24 * 60 })
  })
})

describe('API conversion', () => {
  it('sorts entries, keeps ids and breaks, and lets an open entry run until now', () => {
    const bs = entriesToBlocks([
      { id: 2, clockIn: localIso('2026-11-27', m('13:00')) },
      { id: 1, clockIn: localIso('2026-11-27', m('08:00')), clockOut: localIso('2026-11-27', m('12:00')), breakMinutes: 15 },
    ], m('16:58'))
    expect(show(bs)).toBe('08:00-12:00 13:00-16:55')
    expect(bs.map(b => [b.id, b.breakMinutes, b.running])).toEqual([[1, 15, false], [2, 0, true]])
  })
  it('gives a just-started open entry at least 5 minutes', () => {
    const bs = entriesToBlocks([{ clockIn: localIso('2026-11-27', m('16:55')) }], m('16:57'))
    expect(show(bs)).toBe('16:55-17:00')
  })
  it('turns blocks into a request and omits the end of a running block', () => {
    const req = blocksToRequest('2026-11-27', [block('08:00', '12:00', { id: 1 }), block('12:30', '13:00', { running: true })])
    expect(req[0]).toEqual({ id: 1, clockIn: localIso('2026-11-27', m('08:00')), clockOut: localIso('2026-11-27', m('12:00')), breakMinutes: 0 })
    expect(req[1]!.clockOut).toBeUndefined()
    expect(new Date(req[1]!.clockIn).getHours()).toBe(12)
    expect('notes' in req[0]!).toBe(false)
  })
  it('puts a changed day note on the first block and clears its old place', () => {
    const entries = [{ id: 1, notes: null }, { id: 2, notes: ' Arzt ' }]
    const note = dayNote(entries)
    expect(note).toEqual({ text: ' Arzt ', fromId: 2 })
    const blocks = [block('08:00', '12:00', { id: 1 }), block('13:00', '16:00', { id: 2 }), block('16:30', '17:00')]
    const req = blocksToRequest('2026-11-27', blocks, { ...note, text: 'Arzt 9 Uhr ' })
    expect(req.map(r => r.notes)).toEqual(['Arzt 9 Uhr', '', undefined])
    expect(dayNote([])).toEqual({ text: '', fromId: undefined })
  })
})

describe('validate', () => {
  it('accepts a sorted day and reports broken ones', () => {
    expect(validate([block('08:00', '12:00'), block('12:30', '16:00')])).toBeNull()
    expect(validate([block('08:00', '12:00'), block('11:30', '16:00')])).toBe('overlap')
    expect(validate([block('12:00', '08:00')])).toBe('endBeforeStart')
    expect(validate([block('08:00', '12:00', { running: true }), block('13:00', '14:00')])).toBe('runningNotLast')
  })
})
