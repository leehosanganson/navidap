package tui

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/leehosanganson/navidap/internal/syncer"
	"strings"
	"testing"
)

func TestMusicOrderAndSelection(t *testing.T) {
	tracks := []syncer.Track{{ID: "z", Artist: "Zulu", Title: "Z"}, {ID: "b", Artist: "ado", Album: "B", Year: 2020, Track: 2}, {ID: "a", Artist: "Ado", Album: "B", Year: 2020, Track: 1}, {ID: "c", Artist: "Ado", Album: "C", Year: 2024}, {ID: "u", Artist: "Ado", Album: "Unknown"}}
	m := newModel(syncer.Plan{Add: tracks}, "card")
	for i, id := range []string{"a", "b", "c", "u", "z"} {
		if m.items[i].key != syncer.AddKey(id) {
			t.Fatalf("position %d: %s", i, m.items[i].key)
		}
	}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	focused := m.items[m.cursor].key
	m = key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if m.items[m.cursor].key != focused || m.items[m.cursor].selected {
		t.Fatal("sort lost cursor or selection")
	}
}
func TestHorizontalPageKeys(t *testing.T) {
	m := newModel(syncer.Plan{Add: make([]syncer.Track, 40)}, "card")
	m = key(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.cursor != m.height {
		t.Fatal("right must page down")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.cursor != 0 {
		t.Fatal("left must page up")
	}
}

func TestSortReordersWithoutLosingKeys(t *testing.T) {
	m := newModel(syncer.Plan{Add: []syncer.Track{{ID: "a", Artist: "A", Album: "Z", Year: 2024}, {ID: "b", Artist: "B", Album: "A", Year: 2020}}, Remove: []string{"old.flac"}}, "card")
	m.items[0].selected = false
	m = key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if m.items[0].key != syncer.AddKey("b") || m.cursor != 1 || m.items[1].selected || !m.items[0].selected || m.items[2].selected {
		t.Fatal("reorder lost selections", m.items, m.cursor)
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if m.items[0].music.Year != 2020 || m.items[2].kind != "REMOVE" {
		t.Fatal("year order/removal position")
	}
	a := syncer.Track{Artist: "A", Album: "A", Year: 2020, DiscNumber: 1, Track: 2}
	b := a
	b.DiscNumber = 2
	b.Track = 1
	if musicOrder(a, b, 0) >= 0 {
		t.Fatal("disc order")
	}
	b = a
	b.Year = 0
	if musicOrder(a, b, 2) >= 0 {
		t.Fatal("unknown year must sort last")
	}
}
func TestChooserHorizontalPaging(t *testing.T) {
	tracks := make([]syncer.Track, 30)
	for i := range tracks {
		tracks[i].ID = fmt.Sprint(i)
		tracks[i].Album = "Album"
	}
	c := newCollisionModel([]syncer.Collision{{Path: "Song.flac", Tracks: tracks}})
	n, _ := c.Update(tea.KeyMsg{Type: tea.KeyRight})
	c = n.(collisionModel)
	if c.cursor != c.height || !strings.Contains(ansi.Strip(c.View()), "> ") {
		t.Fatal("chooser page/focus")
	}
	n, _ = c.Update(tea.KeyMsg{Type: tea.KeyLeft})
	c = n.(collisionModel)
	if c.cursor != 0 {
		t.Fatal("chooser page up")
	}
}
