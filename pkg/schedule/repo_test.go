package schedule

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// fakeRow implements pgx.Row for GetOnDuty tests.
type fakeRow struct {
	room string
	err  error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	room, ok := dest[0].(*string)
	if !ok {
		return errors.New("fakeRow: unsupported dest type")
	}
	*room = r.room
	return nil
}

// fakeMaxRow implements pgx.Row for LastGenerated, which scans max(duty_date)
// into a *time.Time (nil for an empty schedule).
type fakeMaxRow struct {
	date *time.Time
	err  error
}

func (r fakeMaxRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	p, ok := dest[0].(**time.Time)
	if !ok {
		return errors.New("fakeMaxRow: unsupported dest type")
	}
	*p = r.date
	return nil
}

// fakeRowData is one row returned by fakeRows.
type fakeRowData struct {
	weekStart time.Time
	room      string
}

// fakeRows implements pgx.Rows for GetUpcoming tests.
type fakeRows struct {
	data []fakeRowData
	pos  int
}

func (r *fakeRows) Close()                                       {}
func (r *fakeRows) Err() error                                   { return nil }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }

// TypeMap is pgx.Rows as of v5.11. nil is a documented answer for a Rows
// that carries no values — the same reason Conn, Values and RawValues
// are nil here: nothing in these tests decodes through pgtype.
func (r *fakeRows) TypeMap() *pgtype.Map { return nil }

func (r *fakeRows) Next() bool {
	if r.pos >= len(r.data) {
		return false
	}
	r.pos++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	row := r.data[r.pos-1]
	ws, ok := dest[0].(*time.Time)
	if !ok {
		return errors.New("fakeRows: unsupported dest[0] type")
	}
	room, ok := dest[1].(*string)
	if !ok {
		return errors.New("fakeRows: unsupported dest[1] type")
	}
	*ws = row.weekStart
	*room = row.room
	return nil
}

// fakeQuerier implements Querier for repo tests, without a live Postgres connection.
type fakeQuerier struct {
	row      pgx.Row
	rows     *fakeRows
	queryErr error
}

func (q fakeQuerier) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return q.row
}

func (q fakeQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if q.queryErr != nil {
		return nil, q.queryErr
	}
	return q.rows, nil
}

func TestGetOnDuty(t *testing.T) {
	now, _ := time.Parse("2006-01-02", "2026-06-18")

	t.Run("room assigned", func(t *testing.T) {
		q := fakeQuerier{row: fakeRow{room: "Zimmer 1"}}
		got, err := GetOnDuty(context.Background(), q, DutyTypeToilet1, now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Room != "Zimmer 1" {
			t.Errorf("got room %q, want %q", got.Room, "Zimmer 1")
		}
	})

	t.Run("no rows", func(t *testing.T) {
		q := fakeQuerier{row: fakeRow{err: pgx.ErrNoRows}}
		got, err := GetOnDuty(context.Background(), q, DutyTypeToilet1, now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.Room != "" {
			t.Errorf("got room %q, want empty", got.Room)
		}
	})

	t.Run("query error", func(t *testing.T) {
		wantErr := errors.New("connection reset")
		q := fakeQuerier{row: fakeRow{err: wantErr}}
		_, err := GetOnDuty(context.Background(), q, DutyTypeToilet1, now)
		if !errors.Is(err, wantErr) {
			t.Errorf("got err %v, want %v", err, wantErr)
		}
	})
}

func TestLastGenerated(t *testing.T) {
	t.Run("returns the stored max date", func(t *testing.T) {
		want := mustDate("2026-08-31")
		q := fakeQuerier{row: fakeMaxRow{date: &want}}
		got, ok, err := LastGenerated(context.Background(), q, DutyTypeFloor)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ok || !got.Equal(want) {
			t.Errorf("got %v, %v, want %v, true", got, ok, want)
		}
	})

	t.Run("empty schedule", func(t *testing.T) {
		q := fakeQuerier{row: fakeMaxRow{date: nil}}
		_, ok, err := LastGenerated(context.Background(), q, DutyTypeFloor)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ok {
			t.Error("got ok=true, want false for an empty schedule")
		}
	})

	t.Run("query error", func(t *testing.T) {
		wantErr := errors.New("connection reset")
		q := fakeQuerier{row: fakeMaxRow{err: wantErr}}
		_, _, err := LastGenerated(context.Background(), q, DutyTypeFloor)
		if !errors.Is(err, wantErr) {
			t.Errorf("got err %v, want %v", err, wantErr)
		}
	})
}

func TestGetUpcoming(t *testing.T) {
	// Thursday 2026-06-18 → weekly event days are the Fridays 06-19, 06-26, 07-03, 07-10.
	from, _ := time.Parse("2006-01-02", "2026-06-18")
	fri1 := mustDate("2026-06-19")
	fri3 := mustDate("2026-07-03")

	t.Run("fills gaps with empty room", func(t *testing.T) {
		q := fakeQuerier{rows: &fakeRows{data: []fakeRowData{
			{weekStart: fri1, room: "Zimmer 1"},
			{weekStart: fri3, room: "Zimmer 6"},
		}}}

		got, err := GetUpcoming(context.Background(), q, DutyTypeToilet1, from, 4)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := []Entry{
			{Date: mustDate("2026-06-19"), Room: "Zimmer 1"},
			{Date: mustDate("2026-06-26"), Room: ""},
			{Date: mustDate("2026-07-03"), Room: "Zimmer 6"},
			{Date: mustDate("2026-07-10"), Room: ""},
		}
		assertEntries(t, got, want)
	})

	t.Run("query error", func(t *testing.T) {
		wantErr := errors.New("connection reset")
		q := fakeQuerier{queryErr: wantErr}
		_, err := GetUpcoming(context.Background(), q, DutyTypeToilet1, from, 4)
		if !errors.Is(err, wantErr) {
			t.Errorf("got err %v, want %v", err, wantErr)
		}
	})

	t.Run("from inside an already-started window skips to the next one", func(t *testing.T) {
		// Saturday 2026-06-20 falls inside the Fri 06-19 – Sun 06-21 window;
		// the plan must lead with the next Friday, not the one already underway.
		insideWindow := mustDate("2026-06-20")
		fri2 := mustDate("2026-06-26")
		fri4 := mustDate("2026-07-10")

		q := fakeQuerier{rows: &fakeRows{data: []fakeRowData{
			{weekStart: fri2, room: "Zimmer 2"},
			{weekStart: fri4, room: "Zimmer 8"},
		}}}

		got, err := GetUpcoming(context.Background(), q, DutyTypeToilet1, insideWindow, 4)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := []Entry{
			{Date: mustDate("2026-06-26"), Room: "Zimmer 2"},
			{Date: mustDate("2026-07-03"), Room: ""},
			{Date: mustDate("2026-07-10"), Room: "Zimmer 8"},
			{Date: mustDate("2026-07-17"), Room: ""},
		}
		assertEntries(t, got, want)
	})
}

func TestGetUpcomingLaundry(t *testing.T) {
	// Monday 2026-07-13 → laundry slots alternate Tue/Fri: 07-14, 07-17, 07-21, 07-24.
	// 07-14 (Tue) and 07-17 (Fri) share ISO week 29 — distinct dates must not collide.
	from, _ := time.Parse("2006-01-02", "2026-07-13")
	tue1 := mustDate("2026-07-14")
	fri1 := mustDate("2026-07-17")

	q := fakeQuerier{rows: &fakeRows{data: []fakeRowData{
		{weekStart: tue1, room: "Zimmer 8"},
		{weekStart: fri1, room: "Zimmer 1"},
	}}}

	got, err := GetUpcoming(context.Background(), q, DutyTypeLaundry, from, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []Entry{
		{Date: mustDate("2026-07-14"), Room: "Zimmer 8"},
		{Date: mustDate("2026-07-17"), Room: "Zimmer 1"},
		{Date: mustDate("2026-07-21"), Room: ""},
		{Date: mustDate("2026-07-24"), Room: ""},
	}
	assertEntries(t, got, want)
}

func mustDate(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

func assertEntries(t *testing.T, got, want []Entry) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if !got[i].Date.Equal(want[i].Date) || got[i].Room != want[i].Room {
			t.Errorf("entry %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// perDutyQuerier answers max(duty_date) differently per duty, which is what
// HorizonGaps needs — one duty short of rows while the others are fine.
type perDutyQuerier struct {
	dates map[DutyType]*time.Time
	err   error
}

func (q perDutyQuerier) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if q.err != nil {
		return fakeMaxRow{err: q.err}
	}
	return fakeMaxRow{date: q.dates[args[0].(DutyType)]}
}

func (q perDutyQuerier) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, errors.New("perDutyQuerier: Query not used")
}

func TestHorizonGaps(t *testing.T) {
	now := mustDate("2026-09-06")
	cutoff := mustDate("2026-10-04") // now + HorizonWeeks
	far := mustDate("2026-12-31")
	near := mustDate("2026-09-25")

	t.Run("reports only what runs out inside the horizon", func(t *testing.T) {
		q := perDutyQuerier{dates: map[DutyType]*time.Time{
			DutyTypeToilet1: &far,
			DutyTypeToilet2: &near,
			DutyTypeFloor:   nil, // no rows at all
			DutyTypeLaundry: &far,
			DutyTypeGarbage: &far,
		}}

		gaps, err := HorizonGaps(context.Background(), q, HorizonDuties(), now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gaps) != 2 {
			t.Fatalf("got %d gaps, want 2: %+v", len(gaps), gaps)
		}
		if gaps[0].Duty != DutyTypeToilet2 || !gaps[0].Planned || !gaps[0].Last.Equal(near) {
			t.Errorf("first gap: got %+v, want toilet2 planned to %s", gaps[0], near)
		}
		if gaps[1].Duty != DutyTypeFloor || gaps[1].Planned {
			t.Errorf("second gap: got %+v, want floor with no planning", gaps[1])
		}
	})

	t.Run("exactly at the horizon is not yet a gap", func(t *testing.T) {
		q := perDutyQuerier{dates: map[DutyType]*time.Time{DutyTypeFloor: &cutoff}}
		gaps, err := HorizonGaps(context.Background(), q, []DutyType{DutyTypeFloor}, now)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gaps) != 0 {
			t.Errorf("got %+v, want no gaps", gaps)
		}
	})

	t.Run("query error is returned", func(t *testing.T) {
		wantErr := errors.New("connection reset")
		q := perDutyQuerier{err: wantErr}
		if _, err := HorizonGaps(context.Background(), q, HorizonDuties(), now); !errors.Is(err, wantErr) {
			t.Errorf("got err %v, want %v", err, wantErr)
		}
	})
}
