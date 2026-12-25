package users

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMonthOf(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// Just past midnight on the 1st in Berlin is still the previous month in UTC.
	now := time.Date(2026, 12, 1, 0, 30, 0, 0, berlin)
	if got := MonthOf(now).Format(time.DateOnly); got != "2026-12-01" {
		t.Errorf("MonthOf = %s, want 2026-12-01", got)
	}
}

func TestCountMessage(t *testing.T) {
	now := time.Date(2026, 12, 11, 22, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		command    bool
		msgs, cmds int
	}{
		{"a message", false, 1, 0},
		{"a command", true, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeExecer{}
			if err := CountMessage(context.Background(), f, 42, now, tc.command); err != nil {
				t.Fatal(err)
			}
			want := []any{int64(42), "2026-12-01", tc.msgs, tc.cmds}
			if len(f.args) != len(want) {
				t.Fatalf("args %v, want %v", f.args, want)
			}
			for i := range want {
				if f.args[i] != want[i] {
					t.Errorf("args %v, want %v", f.args, want)
					break
				}
			}
			if !strings.Contains(f.sql, "ON CONFLICT (tg_user_id, month)") || !strings.Contains(f.sql, "chat_activity.messages + EXCLUDED.messages") {
				t.Errorf("statement does not add to the existing row:\n%s", f.sql)
			}
		})
	}

	t.Run("the error is returned", func(t *testing.T) {
		wantErr := errors.New("connection reset")
		if err := CountMessage(context.Background(), &fakeExecer{err: wantErr}, 1, now, false); !errors.Is(err, wantErr) {
			t.Errorf("got %v", err)
		}
	})
}
