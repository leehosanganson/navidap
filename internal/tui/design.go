package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	accent  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "30", Dark: "86"}).Bold(true)
	muted   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "242", Dark: "245"})
	warning = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "130", Dark: "215"}).Bold(true)
	focus   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "23", Dark: "159"}).Bold(true)
)

func dimensions(w, h int) (int, int) {
	if w <= 0 {
		w = 88
	}
	if h <= 0 {
		h = 24
	}
	return w, h
}
func fit(s string, w int) string {
	if w < 1 {
		return ""
	}
	return ansi.Truncate(s, w, "")
}

func interactiveFits(w, h int) bool {
	w, h = dimensions(w, h)
	return w >= 40 && h >= 14
}

// frame reserves the footer before clipping content, including wide CJK characters.
func frame(w, h int, title, subtitle string, body []string, footer string) string {
	w, h = dimensions(w, h)
	if !interactiveFits(w, h) {
		lines := []string{fit("q quit | Resize to 40x14", w)}
		if h > 1 {
			lines = append(lines, fit("NAVIDAP / "+title, w))
		}
		if h > 2 {
			lines = append(lines, fit("Selection paused until resized", w))
		}
		return strings.Join(lines, "\n")
	}
	lines := []string{accent.Render(" NAVIDAP") + muted.Render("  /  "+title), muted.Render(" " + subtitle), muted.Render(strings.Repeat("─", w))}
	available := h - 5
	for i := 0; i < available; i++ {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		lines = append(lines, fit(line, w))
	}
	lines = append(lines, muted.Render(strings.Repeat("─", w)), fit(" "+footer, w))
	for i := range lines {
		lines[i] = fit(lines[i], w)
	}
	return strings.Join(lines, "\n")
}
func detail(label, value string, w int) string {
	return muted.Render(label+"  ") + fit(clean(value), max(1, w-len(label)-2))
}
func rowLabel(selected bool, label string, current bool) string {
	marker := "  [ ] "
	if selected {
		marker = "  [x] "
	}
	if current {
		marker = ">" + marker[1:]
		return focus.Background(lipgloss.AdaptiveColor{Light: "153", Dark: "236"}).Render(marker + label)
	}
	return marker + label
}
func splitBody(left []string, right []string, w int) []string {
	if w < 96 {
		return left
	}
	lw := w * 3 / 5
	rw := w - lw - 4
	n := max(len(left), len(right))
	result := make([]string, n)
	for i := range result {
		l, r := "", ""
		if i < len(left) {
			l = fit(left[i], lw)
		}
		if i < len(right) {
			r = fit(right[i], rw)
		}
		result[i] = l + strings.Repeat(" ", max(0, lw-ansi.StringWidth(l))) + muted.Render(" | ") + r
	}
	return result
}
func position(cursor, total int) string {
	if total == 0 {
		return "0 / 0"
	}
	return fmt.Sprintf("%d / %d", cursor+1, total)
}
