package tui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
)

type item struct {
	key, label          string
	kind, title, detail string
	selected            bool
	music               syncer.Track
}
type model struct {
	items               []item
	cursor, height      int
	width, screenHeight int
	confirm, accepted   bool
	destination         string
	sortMode            int
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func newModel(plan syncer.Plan, dest string, tracks ...syncer.Track) model {
	metadata := map[string]syncer.Track{}
	for _, t := range tracks {
		metadata[t.ID] = t
	}
	m := model{height: 14, width: 88, screenHeight: 24, destination: clean(dest)}
	for _, t := range plan.Add {
		m.items = append(m.items, item{key: syncer.AddKey(t.ID), label: "ADD     " + clean(t.Title), kind: "ADD", title: clean(t.Title), detail: clean(t.Artist + " / " + t.Album + " -> " + plan.Paths[t.ID]), selected: true, music: t})
	}
	for _, r := range plan.Rename {
		m.items = append(m.items, item{key: syncer.RenameKey(r.ID), label: "RENAME  " + clean(r.To), kind: "RENAME", title: clean(r.To), detail: clean(r.From + " -> " + r.To), selected: true, music: metadata[r.ID]})
	}
	for _, p := range plan.Remove {
		m.items = append(m.items, item{key: syncer.RemoveKey(p), label: "REMOVE  " + clean(p), kind: "REMOVE", title: clean(p), detail: "Remove this managed file from the card.", selected: false})
	}
	m.sortItems()
	m.cursor = 0
	return m
}
func (m model) Init() tea.Cmd { return nil }
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.screenHeight = msg.Height
		m.height = msg.Height - 10
		if m.height < 1 {
			m.height = 1
		}
	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" || key == "q" || key == "esc" {
			return m, tea.Quit
		}
		if !interactiveFits(m.width, m.screenHeight) {
			return m, nil
		}
		if m.confirm {
			if key == "y" {
				m.accepted = true
				return m, tea.Quit
			}
			if key == "n" || key == "enter" {
				m.confirm = false
			}
			return m, nil
		}
		switch key {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
			}
		case "s":
			m.sortMode = (m.sortMode + 1) % 3
			m.sortItems()
		case "pgdown", "right":
			m.cursor = min(max(0, len(m.items)-1), m.cursor+m.height)
		case "pgup", "left":
			m.cursor = max(0, m.cursor-m.height)
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = max(0, len(m.items)-1)
		case " ":
			if len(m.items) > 0 {
				m.items[m.cursor].selected = !m.items[m.cursor].selected
			}
		case "a":
			for i := range m.items {
				m.items[i].selected = true
			}
		case "n":
			for i := range m.items {
				m.items[i].selected = false
			}
		case "enter":
			if len(m.items) > 0 {
				m.confirm = true
			}
		}
	}
	return m, nil
}
func (m model) View() string {
	w, h := dimensions(m.width, m.screenHeight)
	counts := map[string]int{}
	selected := 0
	for _, it := range m.items {
		if it.selected {
			selected++
			counts[it.kind]++
		}
	}
	if m.confirm {
		body := []string{warning.Render(" Apply selected changes?"), fmt.Sprintf(" %d add", counts["ADD"]), fmt.Sprintf(" %d rename", counts["RENAME"]), fmt.Sprintf(" %d remove", counts["REMOVE"]), "", detail(" CARD", m.destination, w), " Unchecked files stay untouched."}
		return frame(w, h, "CONFIRM SYNC", fmt.Sprintf("%d selected changes", selected), body, "y apply | n back | q cancel")
	}
	if len(m.items) == 0 {
		return frame(w, h, "UP TO DATE", "No transfers needed", []string{"", accent.Render(" Your card is in sync."), "", detail(" CARD", m.destination, w)}, "q exit")
	}
	start := max(0, m.cursor-m.height+1)
	end := min(len(m.items), start+m.height)
	listWidth := w
	if w >= 110 {
		listWidth = w*3/4 - 3
	}
	heading := " CHANGE / SONG"
	if listWidth >= 72 {
		heading = "       " + column("ACTION", 7) + column("SONG", max(10, listWidth-53)) + " " + column("ARTIST", 15) + " " + column("ALBUM", 15) + " YEAR"
	}
	left := []string{muted.Render(fit(heading, listWidth))}
	for i := start; i < end; i++ {
		label := songColumns(m.items[i], listWidth-6)
		left = append(left, rowLabel(m.items[i].selected, label, i == m.cursor))
	}
	it := m.items[m.cursor]
	t := it.music
	body := left
	if w >= 110 {
		right := []string{accent.Render("DETAILS"), "", value(t.Artist), value(t.Album), "Year  " + yearLabel(t.Year), "", it.title, "", it.kind, "", it.detail}
		body = browserPanes(left, right, w, listWidth)
	}
	body = append(body, muted.Render(" "+position(m.cursor, len(m.items))+"  "+value(t.Artist)+" / "+value(t.Album)+" / "+yearLabel(t.Year)))
	footer := "space toggle  s sort  left/right page  enter review  q quit"
	if w < 80 {
		footer = "enter review  q quit  s sort  <-/-> page"
	}
	return frame(w, h, "REVIEW CHANGES", "Sort: "+sortNames[m.sortMode]+fmt.Sprintf(" | %d/%d selected", selected, len(m.items)), body, footer)
}

// Select never writes to the card; only an explicit confirmation returns a selection.
func Select(ctx context.Context, plan syncer.Plan, dest string, in io.Reader, out io.Writer) (map[string]bool, bool, error) {
	final, err := tea.NewProgram(newModel(plan, dest), tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithAltScreen()).Run()
	if err != nil {
		return nil, false, err
	}
	m := final.(model)
	selection := map[string]bool{}
	for _, it := range m.items {
		selection[it.key] = it.selected
	}
	return selection, m.accepted, nil
}
