package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/leehosanganson/navidap/internal/syncer"
)

func assertFits(t *testing.T, view string, w, h int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > h {
		t.Fatalf("%d rows exceed height %d", len(lines), h)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > w {
			t.Fatalf("row exceeds width %d: %q", w, line)
		}
	}
}
func TestResponsiveScreens(t *testing.T) {
	for _, size := range [][2]int{{120, 32}, {80, 24}, {40, 15}, {28, 7}, {20, 3}, {1, 1}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			w, h := size[0], size[1]
			msg := tea.WindowSizeMsg{Width: w, Height: h}
			app := newApp(context.Background(), Session{Destination: strings.Repeat("/夜のピエロ", 40), Format: "{song_name}"})
			app.size = msg
			for _, stage := range []string{"home", "loading", "planning", "applying", "done"} {
				app.stage = stage
				assertFits(t, app.View(), w, h)
			}
			tracks := []syncer.Track{}
			for i := 0; i < 40; i++ {
				tracks = append(tracks, syncer.Track{ID: fmt.Sprint(i), Title: strings.Repeat("夜のピエロ", 30), Album: strings.Repeat("Album", 30), Suffix: "flac"})
			}
			review := newModel(syncer.Plan{Add: tracks}, "/card")
			next, _ := review.Update(msg)
			review = next.(model)
			review.cursor = 39
			assertFits(t, review.View(), w, h)
			review.confirm = true
			assertFits(t, review.View(), w, h)
			groups, _ := syncer.Collisions(tracks, "{song_name}")
			chooser := newCollisionModel(groups)
			next, _ = chooser.Update(msg)
			chooser = next.(collisionModel)
			chooser.cursor = 39
			assertFits(t, chooser.View(), w, h)
		})
	}
}
func TestConfirmationShowsDestructiveCount(t *testing.T) {
	m := newModel(syncer.Plan{Remove: []string{"old.flac"}}, "/card")
	m.items[0].selected = true
	m.confirm = true
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "1 remove") || !strings.Contains(view, "y apply") || !strings.Contains(view, "n back") {
		t.Fatal("confirmation lacks clear action counts and escape route", view)
	}
}

func TestSmallWindowBlocksHiddenActions(t *testing.T) {
	for _, size := range [][2]int{{28, 7}, {40, 9}, {20, 2}, {1, 1}} {
		msg := tea.WindowSizeMsg{Width: size[0], Height: size[1]}
		m := newModel(syncer.Plan{Remove: []string{"old.flac"}}, "/card")
		next, _ := m.Update(msg)
		m = next.(model)
		m = key(m, tea.KeyMsg{Type: tea.KeySpace})
		m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
		if m.items[0].selected || m.confirm {
			t.Fatal("hidden selection changed")
		}
		m.confirm = true
		m = key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
		if m.accepted {
			t.Fatal("hidden confirmation accepted")
		}
		if !strings.Contains(ansi.Strip(m.View()), "q") {
			t.Fatal("small window lost quit hint")
		}
		c := newCollisionModel([]syncer.Collision{{Path: "Song.flac", Tracks: []syncer.Track{{ID: "a"}, {ID: "b"}}}})
		n, _ := c.Update(msg)
		c = n.(collisionModel)
		n, _ = c.Update(tea.KeyMsg{Type: tea.KeyEnter})
		c = n.(collisionModel)
		if c.accepted || len(c.choices) > 0 {
			t.Fatal("hidden version accepted")
		}
	}
}
func TestVisibleSelectionCountsAndControls(t *testing.T) {
	for _, w := range []int{40, 80, 120} {
		m := newModel(syncer.Plan{Add: []syncer.Track{{ID: "a", Title: "Visible song"}}, Remove: []string{"old.flac"}}, "/card")
		n, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 14})
		m = n.(model)
		view := ansi.Strip(m.View())
		for _, s := range []string{"> [x] ADD", "enter", "q quit"} {
			if !strings.Contains(view, s) {
				t.Fatalf("missing %q at width %d: %s", s, w, view)
			}
		}
		m.items[1].selected = true
		m.confirm = true
		view = ansi.Strip(m.View())
		for _, s := range []string{"1 add", "0 rename", "1 remove", "y apply", "n back", "q cancel"} {
			if !strings.Contains(view, s) {
				t.Fatalf("confirmation missing %q: %s", s, view)
			}
		}
	}
}
func TestPageNavigation(t *testing.T) {
	tracks := make([]syncer.Track, 30)
	m := newModel(syncer.Plan{Add: tracks}, "card")
	m = key(m, tea.KeyMsg{Type: tea.KeyPgDown})
	if m.cursor != m.height {
		t.Fatal("page down")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnd})
	if m.cursor != 29 {
		t.Fatal("end")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyPgUp})
	if m.cursor != 29-m.height {
		t.Fatal("page up")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyHome})
	if m.cursor != 0 {
		t.Fatal("home")
	}
}
