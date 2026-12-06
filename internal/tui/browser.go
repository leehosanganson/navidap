package tui

import (
	"cmp"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/leehosanganson/navidap/internal/syncer"
)

var sortNames = []string{"artist / year / album", "album / artist / year", "year / artist / album"}

func textOrder(a, b string) int {
	if a == "" && b != "" {
		return 1
	}
	if b == "" && a != "" {
		return -1
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}
func numberOrder(a, b int) int {
	if a <= 0 {
		a = 1 << 30
	}
	if b <= 0 {
		b = 1 << 30
	}
	return cmp.Compare(a, b)
}
func musicOrder(a, b syncer.Track, mode int) int {
	artist, album, year := textOrder(a.Artist, b.Artist), textOrder(a.Album, b.Album), numberOrder(a.Year, b.Year)
	fields := []int{artist, year, album}
	if mode == 1 {
		fields = []int{album, artist, year}
	}
	if mode == 2 {
		fields = []int{year, artist, album}
	}
	fields = append(fields, numberOrder(a.DiscNumber, b.DiscNumber), numberOrder(a.Track, b.Track), textOrder(a.Title, b.Title), strings.Compare(a.ID, b.ID))
	for _, c := range fields {
		if c != 0 {
			return c
		}
	}
	return 0
}
func (m *model) sortItems() {
	focused := ""
	if len(m.items) > 0 {
		focused = m.items[m.cursor].key
	}
	sort.SliceStable(m.items, func(i, j int) bool {
		a, b := m.items[i], m.items[j]
		if (a.kind == "REMOVE") != (b.kind == "REMOVE") {
			return b.kind == "REMOVE"
		}
		if c := musicOrder(a.music, b.music, m.sortMode); c != 0 {
			return c < 0
		}
		return a.key < b.key
	})
	for i := range m.items {
		if m.items[i].key == focused {
			m.cursor = i
			break
		}
	}
}
func column(s string, w int) string {
	s = fit(s, w)
	return s + strings.Repeat(" ", max(0, w-ansi.StringWidth(s)))
}
func yearLabel(y int) string {
	if y <= 0 {
		return "----"
	}
	return fmt.Sprint(y)
}
func value(s string) string {
	if s == "" {
		return "Unknown"
	}
	return clean(s)
}
func songColumns(it item, w int) string {
	prefix := it.kind
	if it.kind == "REMOVE" {
		return prefix + "  " + it.title
	}
	t := it.music
	if w < 66 {
		return prefix + "  " + it.title
	}
	return column(prefix, 7) + column(it.title, max(10, w-47)) + " " + column(value(t.Artist), 15) + " " + column(value(t.Album), 15) + " " + column(yearLabel(t.Year), 5)
}

func browserPanes(left, right []string, w, lw int) []string {
	n := max(len(left), len(right))
	rows := make([]string, n)
	for i := range rows {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		rows[i] = column(l, lw) + muted.Render(" | ") + fit(r, w-lw-3)
	}
	return rows
}
