# Day timeline: breaks as gaps

Spec: [day-breaks-mockup.html](day-breaks-mockup.html) (version 3 accepted on 2026-11-27).

## Decisions

- One UI for all users (no per-user toggle). Existing one-click flows must keep working.
- A break is the gap between two work entries of a day. New UI never writes `breakMinutes`;
  existing entries keep theirs and the timeline shows it read-only ("−30′" badge).
- Clock-in rounds down to 5 minutes (backend). Quick clock-out stays one click without a dialog;
  its end time is rounded down to 5 minutes.
- Monthly report (PDF/CSV): break = `breakMinutes` of all entries + gaps between entries.

## Flows

| Place | Behavior |
| --- | --- |
| Clock in | start = now, floored to 5 min |
| Clock out (active session) | finish dialog: end floored to 5 min, "Pause heute? Keine / Standard / Eigene", timeline |
| Quick clock-out | unchanged one click (start and break from schedule), end floored to 5 min |
| Quick entry (today card, calendar) | unchanged |
| Calendar "Bearbeiten" on a day with work entries and no time-off | timeline dialog |
| Calendar "Manuell" | timeline dialog, proposal from the weekday's schedule (nothing saved until Speichern) |
| Days with time-off | old `DayEntriesEditor` |
| Today card | adds read-only timeline of today and "Tag bearbeiten" |

Standard break: starts 12:00, length = schedule `breakMinutes` of that weekday. If that is 0 or
unset, the dialog preselects "Keine" and "Standard" offers 30 min.

## Timeline dialog behavior

- Start/end of the day are the edges of the first/last block; no separate time fields.
- Click inside a work block: new 30-min break there (15-min grid). Drag blocks and breaks to move
  (5-min steps), drag block edges to resize. Selected item: fine controls and remove.
- Blocks stay inside the visible range while dragging; the range grows by an hour afterwards.
- Footer: "08:00 – 16:55", work, break, difference to target.
- Save: `PUT /api/time-entries/days/{date}` (one transaction).

## Backend

- `PUT /api/time-entries/days/{date}`: replace a day's blocks (see `openapi.yaml`).
- `ClockIn` floors to 5 minutes.
- Report break minutes include gaps.

## Status

- [x] Mock accepted
- [x] API contract in `openapi.yaml`
- [x] Backend endpoint + tests
- [x] Clock-in rounding + test
- [x] Report gap breaks + test
- [x] Frontend: timeline logic + Vitest (`npm test`)
- [x] Frontend: TimelineBar, DayTimelineDialog, TodayStatusCard, wiring in `useDashboard`
- [x] Local check: clock-in, finish dialog, edit/drag, quick clock-out, legacy break badge (390 px, desktop)
- [x] CHANGELOG
- [x] Day note in the timeline dialog (icon in the footer). Shown: first non-empty note of the day.
  Sent only when changed: the first block gets it, the entry that held it before is cleared.
- [x] Deploy
- Open: the old manual entry form (`openManualEntryForm`) is unused by the dashboard and can go.
