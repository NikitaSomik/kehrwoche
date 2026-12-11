package botcmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/NikitaSomik/kehrwoche/pkg/telegram"
	"github.com/NikitaSomik/kehrwoche/pkg/users"
)

const statsDesc = "Wer hat wie viel geschrieben? (nur Admins)"

// StatsRow is one member in /stats: the name the webhook looked up and their
// tally. Left marks someone no longer in the group.
type StatsRow struct {
	Name     string
	Left     bool
	Activity users.Activity
}

// StatsReply renders /stats: two tables, now's month and everything since
// counting began (since), each with messages and commands per member and
// sorted as rows come (users.ActivitySummary puts the most active first). The
// month table leaves out who posted nothing in it.
func StatsReply(rows []StatsRow, now, since time.Time) telegram.Rich {
	title := "📊 Aktivität im Chat"
	if len(rows) == 0 {
		text := "Noch keine Nachrichten gezählt."
		return telegram.Rich{HTML: telegram.Title(title) + "<p>" + telegram.Esc(text) + "</p>", Plain: title + "\n\n" + text}
	}

	month := germanMonth(now)
	total := "Insgesamt seit " + germanMonth(since)
	header := []string{"Name", "Nachrichten", "Befehle"}

	var monthRows, totalRows [][]string
	var plain strings.Builder
	plain.WriteString(title + "\n\n" + month + ":\n")
	for _, r := range rows {
		if r.Activity.Month.Sum() == 0 {
			continue
		}
		monthRows = append(monthRows, statsCells(r, r.Activity.Month))
		fmt.Fprintf(&plain, "%s — %d Nachrichten, %d Befehle\n", r.label(), r.Activity.Month.Messages, r.Activity.Month.Commands)
	}
	if len(monthRows) == 0 {
		plain.WriteString("noch nichts\n")
	}
	plain.WriteString("\n" + total + ":\n")
	for _, r := range rows {
		totalRows = append(totalRows, statsCells(r, r.Activity.Total))
		fmt.Fprintf(&plain, "%s — %d Nachrichten, %d Befehle\n", r.label(), r.Activity.Total.Messages, r.Activity.Total.Commands)
	}

	html := telegram.Title(title) + telegram.Title(month)
	if len(monthRows) == 0 {
		html += "<p>Noch nichts.</p>"
	} else {
		html += telegram.HTMLTable(header, monthRows, telegram.NoHighlight)
	}
	html += telegram.Title(total) + telegram.HTMLTable(header, totalRows, telegram.NoHighlight) +
		"<footer>Gezählt werden nur Nachrichten in der WG-Gruppe, keine Inhalte.</footer>"
	return telegram.Rich{HTML: html, Plain: strings.TrimRight(plain.String(), "\n")}
}

func statsCells(r StatsRow, c users.Counts) []string {
	return []string{r.label(), strconv.Itoa(c.Messages), strconv.Itoa(c.Commands)}
}

func (r StatsRow) label() string {
	name := r.Name
	if name == "" {
		name = "Unbekannt"
	}
	if r.Left {
		name += " (ausgetreten)"
	}
	return name
}

var germanMonths = [...]string{
	"Januar", "Februar", "März", "April", "Mai", "Juni",
	"Juli", "August", "September", "Oktober", "November", "Dezember",
}

// germanMonth is e.g. "Dezember 2026".
func germanMonth(t time.Time) string {
	return germanMonths[t.Month()-1] + " " + strconv.Itoa(t.Year())
}
