package botcmd

import (
	"strings"
	"testing"
	"time"

	"github.com/NikitaSomik/kehrwoche/pkg/users"
)

func TestStatsReply(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	t.Run("nothing counted yet", func(t *testing.T) {
		got := StatsReply(nil, now, time.Time{})
		if !strings.Contains(got.Plain, "Noch keine Nachrichten") || !strings.Contains(got.HTML, "Noch keine Nachrichten") {
			t.Errorf("got %+v", got)
		}
	})

	rows := []StatsRow{
		{Name: "Anna <3", Activity: users.Activity{TgUserID: 1, Month: users.Counts{Messages: 5, Commands: 2}, Total: users.Counts{Messages: 9, Commands: 4}}},
		{Name: "Ben", Left: true, Activity: users.Activity{TgUserID: 2, Total: users.Counts{Messages: 7}}},
		{Activity: users.Activity{TgUserID: 3, Total: users.Counts{Commands: 1}}},
	}
	got := StatsReply(rows, now, since)

	for _, want := range []string{"Dezember 2026", "Insgesamt seit November 2026", "<td>Anna &lt;3</td><td>5</td><td>2</td>", "<td>Anna &lt;3</td><td>9</td><td>4</td>", "<td>Ben (ausgetreten)</td><td>7</td><td>0</td>", "<td>Unbekannt</td>"} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("HTML lacks %q:\n%s", want, got.HTML)
		}
	}
	if strings.Count(got.HTML, "Ben (ausgetreten)") != 1 {
		t.Errorf("Ben posted nothing this month and belongs only in the total:\n%s", got.HTML)
	}
	if strings.Count(got.HTML, "<table") != 2 {
		t.Errorf("want two tables:\n%s", got.HTML)
	}
	for _, want := range []string{"Dezember 2026:\nAnna <3 — 5 Nachrichten, 2 Befehle\n", "Ben (ausgetreten) — 7 Nachrichten, 0 Befehle"} {
		if !strings.Contains(got.Plain, want) {
			t.Errorf("Plain lacks %q:\n%s", want, got.Plain)
		}
	}

	t.Run("a quiet month", func(t *testing.T) {
		got := StatsReply(rows[1:], now, since)
		if !strings.Contains(got.HTML, "Noch nichts.") || !strings.Contains(got.Plain, "noch nichts") {
			t.Errorf("got %+v", got)
		}
	})
}

func TestKnown(t *testing.T) {
	for cmd, want := range map[string]bool{
		"etage": true, "flur_plan": true, "help": true, "start": true, "stats": true,
		"nope": false, "": false,
	} {
		if Known(cmd) != want {
			t.Errorf("Known(%q) = %v, want %v", cmd, !want, want)
		}
	}
}

func TestStatsInMenuAndHelp(t *testing.T) {
	for _, c := range Menu() {
		if c.Command == CmdStats {
			t.Error("/stats is admins-only and must stay out of the group's menu")
		}
	}
	admin := AdminMenu()
	if len(admin) != len(Menu())+1 || admin[len(admin)-2].Command != CmdStats || admin[len(admin)-1].Command != CmdHelp {
		t.Errorf("admin menu should be the group's plus /stats before /help: %+v", admin)
	}
	if !strings.Contains(helpMessage.Plain, "/stats — ") || !strings.Contains(helpMessage.HTML, "/stats") {
		t.Errorf("/help does not mention /stats")
	}
	if _, ok := Lookup(CmdStats); ok {
		t.Error("/stats is answered by the webhook, not through Lookup")
	}
}
