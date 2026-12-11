//go:build integration

package users_test

import (
	"context"
	"testing"
	"time"

	"github.com/NikitaSomik/kehrwoche/internal/pgtest"
	"github.com/NikitaSomik/kehrwoche/pkg/users"
)

// The point of the table: a person is written once however often they use the
// bot, and each later sighting only moves updated_at.
func TestRecordUpsertsOneRow(t *testing.T) {
	conn := pgtest.Connect(t)
	ctx := context.Background()
	const id = int64(987654321)

	read := func() (created, updated time.Time) {
		t.Helper()
		if err := conn.QueryRow(ctx,
			`SELECT created_at, updated_at FROM users WHERE tg_user_id = $1`, id,
		).Scan(&created, &updated); err != nil {
			t.Fatalf("read row: %v", err)
		}
		return created, updated
	}

	if err := users.Record(ctx, conn, id); err != nil {
		t.Fatalf("first record: %v", err)
	}
	created1, updated1 := read()

	if err := users.Record(ctx, conn, id); err != nil {
		t.Fatalf("second record: %v", err)
	}
	created2, updated2 := read()

	var rows int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 1 {
		t.Errorf("got %d rows, want 1 — the repeat inserted instead of updating", rows)
	}
	if !created2.Equal(created1) {
		t.Errorf("created_at moved from %s to %s; it must record the first sighting", created1, created2)
	}
	if !updated2.After(updated1) {
		t.Errorf("updated_at did not advance: %s then %s", updated1, updated2)
	}
}

// The onboarding's transitions, against the real constraints: a request is
// filed once, decided once, a room needs approval, and the CHECKs hold.
func TestOnboardingTransitions(t *testing.T) {
	conn := pgtest.Connect(t)
	ctx := context.Background()
	const id = int64(555)

	mustGet := func(want users.User) {
		t.Helper()
		got, found, err := users.Get(ctx, conn, id)
		if err != nil || !found {
			t.Fatalf("get: found=%v err=%v", found, err)
		}
		// Compared apart: pgx hands the timestamp back in the local zone.
		if !got.InviteExpires.Equal(want.InviteExpires) {
			t.Errorf("expires %v, want %v", got.InviteExpires, want.InviteExpires)
		}
		// joined_at is the database's now(): only whether it is set is checked.
		if got.JoinedAt.IsZero() != want.JoinedAt.IsZero() {
			t.Errorf("joined_at %v, want set=%v", got.JoinedAt, !want.JoinedAt.IsZero())
		}
		got.InviteExpires, want.InviteExpires = time.Time{}, time.Time{}
		got.JoinedAt, want.JoinedAt = time.Time{}, time.Time{}
		if got != want {
			t.Errorf("got %+v, want %+v", got, want)
		}
	}

	if _, found, err := users.Get(ctx, conn, id); err != nil || found {
		t.Fatalf("unknown user: found=%v err=%v", found, err)
	}

	// Seen before the onboarding: the request still goes through.
	if err := users.Record(ctx, conn, id); err != nil {
		t.Fatal(err)
	}
	mustGet(users.User{})

	if ok, err := users.SetApprovedRoom(ctx, conn, id, 3); err != nil || ok {
		t.Fatalf("room before approval: ok=%v err=%v", ok, err)
	}
	if ok, err := users.RequestJoin(ctx, conn, id); err != nil || !ok {
		t.Fatalf("first request: ok=%v err=%v", ok, err)
	}
	if ok, err := users.RequestJoin(ctx, conn, id); err != nil || ok {
		t.Fatalf("second request: ok=%v err=%v", ok, err)
	}
	mustGet(users.User{Status: users.StatusPending})

	if err := users.CancelRequest(ctx, conn, id); err != nil {
		t.Fatal(err)
	}
	mustGet(users.User{})
	if ok, err := users.RequestJoin(ctx, conn, id); err != nil || !ok {
		t.Fatalf("request after cancel: ok=%v err=%v", ok, err)
	}

	if ok, err := users.Decide(ctx, conn, id, true); err != nil || !ok {
		t.Fatalf("approve: ok=%v err=%v", ok, err)
	}
	if ok, err := users.Decide(ctx, conn, id, false); err != nil || ok {
		t.Fatalf("second decision: ok=%v err=%v", ok, err)
	}
	if ok, err := users.SetApprovedRoom(ctx, conn, id, 3); err != nil || !ok {
		t.Fatalf("room: ok=%v err=%v", ok, err)
	}
	mustGet(users.User{Status: users.StatusApproved, Room: 3})
	expires := time.Date(2026, 11, 2, 21, 30, 0, 0, time.UTC)
	if ok, err := users.SetInviteLink(ctx, conn, id, "https://t.me/+x", expires); err != nil || !ok {
		t.Fatalf("link: ok=%v err=%v", ok, err)
	}
	mustGet(users.User{Status: users.StatusApproved, Room: 3, InviteLink: "https://t.me/+x", InviteExpires: expires})

	if ok, err := users.MarkJoined(ctx, conn, id); err != nil || !ok {
		t.Fatalf("joined: ok=%v err=%v", ok, err)
	}
	mustGet(users.User{Room: 3, JoinedAt: time.Now()})
	if ok, err := users.RequestJoin(ctx, conn, id); err != nil || !ok {
		t.Fatalf("request after leaving: ok=%v err=%v", ok, err)
	}
	// A former member picks the room again; joined_at stays.
	mustGet(users.User{Status: users.StatusPending, JoinedAt: time.Now()})

	// Leaving is recorded, also for a member the bot has never seen, and a
	// join through the onboarding clears it.
	const oldTimer = int64(557)
	for _, uid := range []int64{id, oldTimer} {
		if err := users.MarkLeft(ctx, conn, uid); err != nil {
			t.Fatal(err)
		}
		if u, found, err := users.Get(ctx, conn, uid); err != nil || !found || u.LeftAt.IsZero() || !u.FormerMember() {
			t.Errorf("user %d after leaving: %+v found=%v err=%v", uid, u, found, err)
		}
	}
	if _, err := conn.Exec(ctx, `UPDATE users SET status = 'approved' WHERE tg_user_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if ok, err := users.MarkJoined(ctx, conn, id); err != nil || !ok {
		t.Fatalf("joined again: ok=%v err=%v", ok, err)
	}
	if u, _, err := users.Get(ctx, conn, id); err != nil || !u.LeftAt.IsZero() {
		t.Errorf("left_at after joining again: %+v err=%v", u, err)
	}

	for _, room := range []int{0, 9} {
		if _, err := conn.Exec(ctx, `UPDATE users SET room = $2 WHERE tg_user_id = $1`, id, room); err == nil {
			t.Errorf("room %d passed the CHECK", room)
		}
	}

	// A rejected user stays rejected: a new /start files nothing.
	const other = int64(556)
	if _, err := users.RequestJoin(ctx, conn, other); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Decide(ctx, conn, other, false); err != nil {
		t.Fatal(err)
	}
	if ok, err := users.RequestJoin(ctx, conn, other); err != nil || ok {
		t.Errorf("request after rejection: ok=%v err=%v", ok, err)
	}
}

// Counting adds to the member's row for the month, and the summary splits the
// current month from the total, most active this month first.
func TestActivity(t *testing.T) {
	conn := pgtest.Connect(t)
	ctx := context.Background()
	nov := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	count := func(id int64, at time.Time, command bool, n int) {
		t.Helper()
		for range n {
			if err := users.CountMessage(ctx, conn, id, at, command); err != nil {
				t.Fatalf("count: %v", err)
			}
		}
	}
	count(1, nov, false, 10) // busy last month, quiet now
	count(1, dec, true, 1)
	count(2, dec, false, 3)
	count(2, dec, true, 2)

	got, since, err := users.ActivitySummary(ctx, conn, dec)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if since.Format(time.DateOnly) != "2026-11-01" {
		t.Errorf("since = %s, want 2026-11-01", since)
	}
	want := []users.Activity{
		{TgUserID: 2, Month: users.Counts{Messages: 3, Commands: 2}, Total: users.Counts{Messages: 3, Commands: 2}},
		{TgUserID: 1, Month: users.Counts{Commands: 1}, Total: users.Counts{Messages: 10, Commands: 1}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %+v, want %+v", i, got[i], want[i])
		}
	}

	var rows int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM chat_activity`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 3 {
		t.Errorf("got %d rows, want one per member and month (3)", rows)
	}
}
