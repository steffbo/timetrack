package timeentries_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/steffbo/timetrack/backend/internal/api"
	"github.com/steffbo/timetrack/backend/internal/clock"
	"github.com/steffbo/timetrack/backend/internal/domain"
	"github.com/steffbo/timetrack/backend/internal/testutil"
	te "github.com/steffbo/timetrack/backend/internal/timeentries"
)

var h *testutil.Harness
var ctx = context.Background()

// Monday: deterministic current-date input for tests.
var now = time.Date(2030, 1, 14, 18, 0, 0, 0, time.UTC)

func TestMain(m *testing.M) {
	var err error
	h, err = testutil.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	h.Close(ctx)
	os.Exit(code)
}
func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func ptr[T any](v T) *T { return &v }
func setup(t *testing.T) (te.Service, te.Repository, int64, int64) {
	t.Helper()
	h.Reset(t)
	uid := h.User(t, "test@example.com", domain.User, nil)
	other := h.User(t, "other@example.com", domain.User, nil)
	for _, id := range []int64{uid, other} {
		_, err := h.Pool.Exec(ctx, `INSERT INTO working_hours(user_id,weekday,hours,is_working_day)
   SELECT $1,n,CASE WHEN n<6 THEN 8 ELSE 0 END,n<6 FROM generate_series(1,7)n`, id)
		check(t, err)
	}
	return te.Service{Pool: h.Pool, Clock: clock.Fixed{Time: now}}, te.Repository{DB: h.Pool}, uid, other
}
func completed(t *testing.T, r te.Repository, uid int64, date time.Time, hours float64) te.Entry {
	t.Helper()
	in := time.Date(date.Year(), date.Month(), date.Day(), 8, 0, 0, 0, time.UTC)
	out := in.Add(time.Duration(hours * float64(time.Hour)))
	e, err := r.Save(ctx, te.Entry{UserID: uid, EntryDate: in, ClockIn: in, ClockOut: &out,
		EntryType: "WORK"}, now)
	check(t, err)
	return e
}
func requireError(t *testing.T, err error, part string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), part) {
		t.Fatalf("expected %q, got %v", part, err)
	}
}
func list(t *testing.T, s te.Service, uid int64, start, end *time.Time) []te.Entry {
	t.Helper()
	v, err := s.List(ctx, uid, start, end)
	check(t, err)
	return v
}
func summary(t *testing.T, s te.Service, uid int64, start, end time.Time) []api.DailySummaryResponse {
	t.Helper()
	v, err := s.Summary(ctx, uid, start, end)
	check(t, err)
	return v
}
func day() time.Time { return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC) }

// Time entry integration cases cover each domain assertion.
func TestShouldClockInSuccessfully(t *testing.T) {
	s, _, uid, _ := setup(t)
	e, err := s.ClockIn(ctx, uid, ptr("Starting work"))
	check(t, err)
	if e.ID == 0 || e.UserID != uid || e.ClockIn.IsZero() || e.ClockOut != nil || !e.EntryDate.Equal(day()) ||
		e.EntryType != "WORK" || e.Notes == nil || *e.Notes != "Starting work" || !e.Response().IsActive {
		t.Fatal(e)
	}
}
func TestShouldFailToClockInWhenAlreadyClockedIn(t *testing.T) {
	s, _, uid, _ := setup(t)
	_, err := s.ClockIn(ctx, uid, nil)
	check(t, err)
	_, err = s.ClockIn(ctx, uid, nil)
	requireError(t, err, "Bereits eingecheckt")
}
func TestShouldAllowDifferentUsersToClockInSimultaneously(t *testing.T) {
	s, _, uid, other := setup(t)
	for _, id := range []int64{uid, other} {
		e, err := s.ClockIn(ctx, id, nil)
		check(t, err)
		if e.UserID != id || e.ClockOut != nil {
			t.Fatal(e)
		}
	}
}
func TestShouldClockOutSuccessfully(t *testing.T) {
	s, _, uid, _ := setup(t)
	in, err := s.ClockIn(ctx, uid, ptr("Morning session"))
	check(t, err)
	s.Clock = clock.Fixed{Time: now.Add(time.Second)}
	e, err := s.ClockOut(ctx, uid, ptr("End of day"))
	check(t, err)
	if e.ID != in.ID || e.ClockOut == nil || !e.ClockOut.After(e.ClockIn) || e.Response().IsActive ||
		e.HoursWorked() == nil || *e.HoursWorked() < 0 || e.Notes == nil || *e.Notes != "End of day" {
		t.Fatal(e)
	}
}
func TestShouldFailToClockOutWhenNotClockedIn(t *testing.T) {
	s, _, uid, _ := setup(t)
	_, err := s.ClockOut(ctx, uid, nil)
	requireError(t, err, "Nicht eingecheckt")
}
func TestShouldUpdateNotesWhenClockingOut(t *testing.T) {
	s, _, uid, _ := setup(t)
	_, err := s.ClockIn(ctx, uid, ptr("Initial notes"))
	check(t, err)
	s.Clock = clock.Fixed{Time: now.Add(time.Second)}
	e, err := s.ClockOut(ctx, uid, ptr("Updated notes"))
	check(t, err)
	if e.Notes == nil || *e.Notes != "Updated notes" {
		t.Fatal(e)
	}
}
func TestShouldGetAllTimeEntriesForUser(t *testing.T) {
	s, r, uid, _ := setup(t)
	for i := 0; i < 3; i++ {
		completed(t, r, uid, day().AddDate(0, 0, -i), 8)
	}
	if v := list(t, s, uid, nil, nil); len(v) != 3 {
		t.Fatal(v)
	}
}
func TestShouldGetTimeEntriesWithinDateRange(t *testing.T) {
	s, r, uid, _ := setup(t)
	start, end := day().AddDate(0, 0, -5), day().AddDate(0, 0, -1)
	dates := []time.Time{start.AddDate(0, 0, -1), start, start.AddDate(0, 0, 2), end, end.AddDate(0, 0, 1)}
	for _, d := range dates {
		completed(t, r, uid, d, 8)
	}
	if v := list(t, s, uid, &start, &end); len(v) != 3 {
		t.Fatal(v)
	}
}
func TestShouldReturnEntriesSortedByClockInDescending(t *testing.T) {
	s, r, uid, _ := setup(t)
	for i := 2; i >= 0; i-- {
		completed(t, r, uid, day().AddDate(0, 0, -i), 8)
	}
	v := list(t, s, uid, nil, nil)
	if len(v) != 3 {
		t.Fatal(v)
	}
	for i, e := range v {
		if !e.EntryDate.Equal(day().AddDate(0, 0, -i)) {
			t.Fatal(v)
		}
	}
}
func TestShouldNotReturnOtherUsersEntries(t *testing.T) {
	s, r, uid, other := setup(t)
	completed(t, r, uid, day(), 8)
	completed(t, r, other, day(), 8)
	v := list(t, s, uid, nil, nil)
	if len(v) != 1 || v[0].UserID != uid {
		t.Fatal(v)
	}
}
func TestShouldCalculateDailySummaryWithMatchedHours(t *testing.T) {
	s, r, uid, _ := setup(t)
	completed(t, r, uid, day(), 8)
	v := summary(t, s, uid, day(), day())
	if len(v) != 1 {
		t.Fatal(v)
	}
	e := v[0]
	if !e.Date.Time.Equal(day()) || e.ActualHours != 8 || e.ExpectedHours <= 0 || e.Status != "MATCHED" ||
		e.Entries == nil || len(*e.Entries) != 1 {
		t.Fatal(e)
	}
}
func TestShouldCalculateDailySummaryWithBelowExpectedHours(t *testing.T) {
	s, r, uid, _ := setup(t)
	completed(t, r, uid, day(), 6)
	e := summary(t, s, uid, day(), day())[0]
	if e.ActualHours != 6 || e.Status != "BELOW_EXPECTED" {
		t.Fatal(e)
	}
}
func TestShouldCalculateDailySummaryWithAboveExpectedHours(t *testing.T) {
	s, r, uid, _ := setup(t)
	completed(t, r, uid, day(), 10)
	e := summary(t, s, uid, day(), day())[0]
	if e.ActualHours != 10 || e.Status != "ABOVE_EXPECTED" {
		t.Fatal(e)
	}
}
func TestShouldShowNoEntryStatusForDaysWithoutEntries(t *testing.T) {
	s, _, uid, _ := setup(t)
	e := summary(t, s, uid, day(), day())[0]
	if e.ActualHours != 0 || e.Status != "NO_ENTRY" || e.Entries == nil || len(*e.Entries) != 0 {
		t.Fatal(e)
	}
}
func TestShouldGenerateSummaryForDateRange(t *testing.T) {
	s, r, uid, _ := setup(t)
	start := day().AddDate(0, 0, -3)
	completed(t, r, uid, start, 8)
	completed(t, r, uid, day(), 8)
	if v := summary(t, s, uid, start, day()); len(v) != 4 {
		t.Fatal(v)
	}
}
func TestShouldAggregateMultipleEntriesPerDay(t *testing.T) {
	s, r, uid, _ := setup(t)
	completed(t, r, uid, day(), 4)
	completed(t, r, uid, day(), 4)
	e := summary(t, s, uid, day(), day())[0]
	if e.ActualHours != 8 || len(*e.Entries) != 2 {
		t.Fatal(e)
	}
}

// at returns the wall time (UTC location, as stored) hours after day(); expected values use it.
func at(h float64) time.Time { return day().Add(time.Duration(h * float64(time.Hour))) }

// localAt returns the same wall time as an instant in the local zone, as API clients send it.
func localAt(h float64) time.Time {
	return time.Date(day().Year(), day().Month(), day().Day(), 0, 0, 0, 0, time.Local).
		Add(time.Duration(h * float64(time.Hour)))
}

// block builds a request block from hours on day(); outH < 0 leaves it open.
func block(inH, outH float64) api.DayBlock {
	b := api.DayBlock{ClockIn: localAt(inH)}
	if outH >= 0 {
		b.ClockOut = ptr(localAt(outH))
	}
	return b
}

// insert stores an entry on date from inH to outH hours (outH < 0 leaves it open).
func insert(t *testing.T, r te.Repository, uid int64, date time.Time, inH, outH float64, brk int,
	notes *string,
) te.Entry {
	t.Helper()
	in := date.Add(time.Duration(inH * float64(time.Hour)))
	var out *time.Time
	if outH >= 0 {
		out = ptr(date.Add(time.Duration(outH * float64(time.Hour))))
	}
	e, err := r.Save(ctx, te.Entry{UserID: uid, EntryDate: date, ClockIn: in, ClockOut: out,
		BreakMinutes: brk, Notes: notes, EntryType: "WORK"}, now)
	check(t, err)
	return e
}
func TestShouldSplitEntryKeepingIDNotesAndBreak(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := insert(t, r, uid, day(), 8, 16, 15, ptr("Notiz"))
	first := block(8, 12)
	first.Id, first.BreakMinutes = ptr(e.ID), ptr(15)
	out, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{first, block(12.5, 16)})
	check(t, err)
	if len(out) != 2 || out[0].ID != e.ID || out[1].ID == e.ID {
		t.Fatal(out)
	}
	if out[0].Notes == nil || *out[0].Notes != "Notiz" || out[0].BreakMinutes != 15 ||
		out[0].ClockOut == nil || !out[0].ClockOut.Equal(at(12)) {
		t.Fatal(out[0])
	}
	if !out[1].ClockIn.Equal(at(12.5)) || out[1].ClockOut == nil || !out[1].ClockOut.Equal(at(16)) ||
		out[1].BreakMinutes != 0 || out[1].EntryType != "WORK" {
		t.Fatal(out[1])
	}
	if stored := list(t, s, uid, ptr(day()), ptr(day())); len(stored) != 2 {
		t.Fatal(stored)
	}
}
func TestShouldSetAndClearNotes(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := insert(t, r, uid, day(), 8, 12, 0, ptr("alt"))
	first := block(8, 12)
	first.Id, first.Notes = ptr(e.ID), ptr("neu")
	second := block(13, 16)
	second.Notes = ptr("zweiter")
	out, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{first, second})
	check(t, err)
	if out[0].Notes == nil || *out[0].Notes != "neu" || out[1].Notes == nil || *out[1].Notes != "zweiter" {
		t.Fatal(out)
	}
	first.Notes, second.Id, second.Notes = ptr(""), ptr(out[1].ID), nil
	out, err = s.ReplaceDay(ctx, uid, day(), []api.DayBlock{first, second})
	check(t, err)
	if out[0].Notes != nil || out[1].Notes == nil || *out[1].Notes != "zweiter" {
		t.Fatal(out)
	}
}
func TestShouldDeleteUnreferencedEntriesAndEmptyListDeletesAll(t *testing.T) {
	s, r, uid, _ := setup(t)
	keep := insert(t, r, uid, day(), 8, 9, 0, nil)
	insert(t, r, uid, day(), 10, 11, 0, nil)
	insert(t, r, uid, day().AddDate(0, 0, -1), 8, 9, 0, nil)
	first := block(8, 9)
	first.Id = ptr(keep.ID)
	out, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{first})
	check(t, err)
	if len(out) != 1 || out[0].ID != keep.ID {
		t.Fatal(out)
	}
	if stored := list(t, s, uid, ptr(day()), ptr(day())); len(stored) != 1 {
		t.Fatal(stored)
	}
	out, err = s.ReplaceDay(ctx, uid, day(), []api.DayBlock{})
	check(t, err)
	if out == nil || len(out) != 0 {
		t.Fatal(out)
	}
	if stored := list(t, s, uid, ptr(day()), ptr(day())); len(stored) != 0 {
		t.Fatal(stored)
	}
	if other := list(t, s, uid, nil, nil); len(other) != 1 {
		t.Fatal("entries of other dates were touched", other)
	}
}
func TestShouldRejectInvalidDayReplacementsAndKeepEntries(t *testing.T) {
	s, r, uid, _ := setup(t)
	orig := insert(t, r, uid, day(), 8, 10, 0, nil)
	yesterday := day().AddDate(0, 0, -1)
	foreignDay := block(8, 9)
	foreignDay.ClockIn = yesterday.Add(8 * time.Hour)
	foreignDay.ClockOut = ptr(yesterday.Add(9 * time.Hour))
	negative := block(8, 9)
	negative.BreakMinutes = ptr(-1)
	cases := map[string]struct {
		date   time.Time
		blocks []api.DayBlock
		want   string
	}{
		"overlap":             {day(), []api.DayBlock{block(8, 12), block(11, 13)}, "überschneiden"},
		"unsorted":            {day(), []api.DayBlock{block(12, 13), block(8, 9)}, "sortiert"},
		"block on other date": {day(), []api.DayBlock{foreignDay}, "angegebenen Datum"},
		"open not last":       {day(), []api.DayBlock{{ClockIn: at(8)}, block(9, 10)}, "Nur der letzte"},
		"open on past date":   {yesterday, []api.DayBlock{{ClockIn: yesterday.Add(8 * time.Hour)}}, "nur für heute"},
		"negative break":      {day(), []api.DayBlock{negative}, "negativ"},
		"clock out before in": {day(), []api.DayBlock{block(10, 9)}, "must be after"},
	}
	for name, c := range cases {
		_, err := s.ReplaceDay(ctx, uid, c.date, c.blocks)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: expected %q, got %v", name, c.want, err)
		}
		if stored := list(t, s, uid, nil, nil); len(stored) != 1 || stored[0].ID != orig.ID ||
			stored[0].ClockOut == nil || !stored[0].ClockOut.Equal(at(10)) {
			t.Fatalf("%s: entries changed: %v", name, stored)
		}
	}
}
func TestShouldRejectForeignEntryWithoutChangingAnything(t *testing.T) {
	s, r, uid, other := setup(t)
	own := insert(t, r, uid, day(), 8, 10, 0, nil)
	foreign := insert(t, r, other, day(), 12, 14, 0, nil)
	changed := block(8, 9)
	changed.Id = ptr(own.ID)
	stolen := block(12, 13)
	stolen.Id = ptr(foreign.ID)
	_, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{changed, stolen})
	requireError(t, err, "keine Berechtigung")
	gotOwn, err := r.Find(ctx, own.ID)
	check(t, err)
	gotForeign, err := r.Find(ctx, foreign.ID)
	check(t, err)
	if !gotOwn.ClockOut.Equal(at(10)) || gotForeign.UserID != other || !gotForeign.ClockOut.Equal(at(14)) {
		t.Fatal(gotOwn, gotForeign)
	}
}
func TestShouldAllowOpenLastBlockForToday(t *testing.T) {
	s, _, uid, _ := setup(t)
	out, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{block(8, 12), {ClockIn: at(13)}})
	check(t, err)
	if len(out) != 2 || out[0].ClockOut == nil || out[1].ClockOut != nil {
		t.Fatal(out)
	}
}
func TestShouldRejectOpenBlockWhileOtherDateHasActiveEntry(t *testing.T) {
	s, r, uid, _ := setup(t)
	insert(t, r, uid, day().AddDate(0, 0, -1), 8, -1, 0, nil)
	_, err := s.ReplaceDay(ctx, uid, day(), []api.DayBlock{{ClockIn: at(14)}})
	requireError(t, err, "Cannot create manual entry while an active session exists")
	// A closed block does not create a second open entry, so it is accepted.
	_, err = s.ReplaceDay(ctx, uid, day(), []api.DayBlock{block(8, 9)})
	check(t, err)
}
func TestShouldFloorClockInToFiveMinutes(t *testing.T) {
	s, _, uid, _ := setup(t)
	s.Clock = clock.Fixed{Time: time.Date(2030, 1, 14, 8, 4, 30, 0, time.UTC)}
	e, err := s.ClockIn(ctx, uid, nil)
	check(t, err)
	if !e.ClockIn.Equal(at(8)) {
		t.Fatal(e.ClockIn)
	}
}
func updateRequest(e te.Entry) api.UpdateTimeEntryRequest {
	return api.UpdateTimeEntryRequest{ClockIn: e.ClockIn, ClockOut: e.ClockOut, EntryType: "WORK"}
}
func TestShouldUpdateTimeEntrySuccessfully(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := completed(t, r, uid, day(), 8)
	req := api.UpdateTimeEntryRequest{ClockIn: now.Add(-9 * time.Hour), ClockOut: ptr(now.Add(-time.Hour)),
		EntryType: "WORK", BreakMinutes: ptr(0), Notes: ptr("Updated notes")}
	v, err := s.Update(ctx, uid, e.ID, req)
	check(t, err)
	if v.ID != e.ID || !v.Response().ClockIn.Equal(req.ClockIn) || !v.Response().ClockOut.Equal(*req.ClockOut) ||
		v.Notes == nil || *v.Notes != "Updated notes" {
		t.Fatal(v)
	}
}
func TestShouldUpdateBreakMinutesSuccessfully(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := completed(t, r, uid, day(), 8)
	req := updateRequest(e)
	req.BreakMinutes = ptr(30)
	req.Notes = ptr("With break")
	v, err := s.Update(ctx, uid, e.ID, req)
	check(t, err)
	if v.BreakMinutes != 30 || *v.HoursWorked() >= 8 || *v.HoursWorked() != 7.5 {
		t.Fatal(v)
	}
}
func TestShouldFailToUpdateNonExistentEntry(t *testing.T) {
	s, _, uid, _ := setup(t)
	_, err := s.Update(ctx, uid, 99999, api.UpdateTimeEntryRequest{})
	requireError(t, err, "nicht gefunden")
}
func TestShouldFailToUpdateOtherUsersEntry(t *testing.T) {
	s, r, uid, other := setup(t)
	e := completed(t, r, other, day(), 8)
	_, err := s.Update(ctx, uid, e.ID, updateRequest(e))
	requireError(t, err, "keine Berechtigung")
}
func TestShouldFailToUpdateWithClockOutBeforeClockIn(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := completed(t, r, uid, day(), 8)
	req := updateRequest(e)
	req.ClockIn = now
	req.ClockOut = ptr(now.Add(-time.Hour))
	_, err := s.Update(ctx, uid, e.ID, req)
	requireError(t, err, "Checkout-Zeit muss nach der Checkin-Zeit liegen")
}
func TestShouldDeleteTimeEntrySuccessfully(t *testing.T) {
	s, r, uid, _ := setup(t)
	e := completed(t, r, uid, day(), 8)
	check(t, s.Delete(ctx, uid, e.ID))
	_, err := r.Find(ctx, e.ID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
}
func TestShouldFailToDeleteNonExistentEntry(t *testing.T) {
	s, _, uid, _ := setup(t)
	requireError(t, s.Delete(ctx, uid, 99999), "nicht gefunden")
}
func TestShouldFailToDeleteOtherUsersEntry(t *testing.T) {
	s, r, uid, other := setup(t)
	e := completed(t, r, other, day(), 8)
	requireError(t, s.Delete(ctx, uid, e.ID), "keine Berechtigung")
}
