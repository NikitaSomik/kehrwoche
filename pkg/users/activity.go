package users

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// The chat_activity table: per member and calendar month, how many messages
// they posted in the WG group and how many bot commands they ran there. Only
// the counts are stored, like the rest of this package stores no names.

// Lister is the read side for queries returning several rows.
type Lister interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Counts is one member's tally over some span.
type Counts struct {
	Messages int
	Commands int
}

// Sum is everything they posted.
func (c Counts) Sum() int { return c.Messages + c.Commands }

// Activity is a member's tally for one month and since counting began.
type Activity struct {
	TgUserID int64
	Month    Counts
	Total    Counts
}

// MonthOf is the first day of t's month, in t's location: the key a count is
// filed under. Pass a time in Europe/Berlin.
func MonthOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

// CountMessage adds one message by tgUserID to the month of now, as a bot
// command when command is set. A single upsert, so concurrent webhook calls
// for the same member each add exactly one.
func CountMessage(ctx context.Context, conn Execer, tgUserID int64, now time.Time, command bool) error {
	msgs, cmds := 1, 0
	if command {
		msgs, cmds = 0, 1
	}
	_, err := conn.Exec(ctx,
		`INSERT INTO chat_activity (tg_user_id, month, messages, commands) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (tg_user_id, month) DO UPDATE
		 SET messages = chat_activity.messages + EXCLUDED.messages,
		     commands = chat_activity.commands + EXCLUDED.commands`,
		tgUserID, MonthOf(now).Format(time.DateOnly), msgs, cmds,
	)
	return err
}

// ActivitySummary returns every member counted so far with their tally for
// now's month and in total, most active this month first, then most active
// overall. since is the first month counted; zero when nothing is.
func ActivitySummary(ctx context.Context, conn Lister, now time.Time) (out []Activity, since time.Time, err error) {
	rows, err := conn.Query(ctx,
		`SELECT tg_user_id,
		        COALESCE(SUM(messages) FILTER (WHERE month = $1), 0),
		        COALESCE(SUM(commands) FILTER (WHERE month = $1), 0),
		        SUM(messages), SUM(commands), MIN(month)
		 FROM chat_activity
		 GROUP BY tg_user_id`,
		MonthOf(now).Format(time.DateOnly),
	)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Activity
		var first time.Time
		if err := rows.Scan(&a.TgUserID, &a.Month.Messages, &a.Month.Commands, &a.Total.Messages, &a.Total.Commands, &first); err != nil {
			return nil, time.Time{}, err
		}
		if since.IsZero() || first.Before(since) {
			since = first
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, err
	}
	slices.SortFunc(out, func(a, b Activity) int {
		return cmp.Or(
			cmp.Compare(b.Month.Sum(), a.Month.Sum()),
			cmp.Compare(b.Total.Sum(), a.Total.Sum()),
			cmp.Compare(a.TgUserID, b.TgUserID),
		)
	})
	return out, since, nil
}
