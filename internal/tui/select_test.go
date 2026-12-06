package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
	"strings"
	"testing"
)

func key(m model, k tea.KeyMsg) model { next, _ := m.Update(k); return next.(model) }
func TestSelectionAndConfirmation(t *testing.T) {
	m := newModel(syncer.Plan{Add: []syncer.Track{{ID: "a", Title: "Song"}}, Paths: map[string]string{"a": "Song.mp3"}, Remove: []string{"old.mp3"}}, "/card")
	if !m.items[0].selected || m.items[1].selected {
		t.Fatal("unsafe defaults")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if !m.items[1].selected {
		t.Fatal("toggle failed")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.accepted || !m.confirm {
		t.Fatal("enter applied changes without confirmation")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if !m.accepted {
		t.Fatal("explicit confirmation ignored")
	}
}
func TestCancelAndResize(t *testing.T) {
	m := newModel(syncer.Plan{Remove: []string{"old.mp3"}}, "\x1b[2J/card")
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	m = key(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.accepted {
		t.Fatal("cancel applied changes")
	}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 20, Height: 2})
	m = updated.(model)
	if m.height != 1 {
		t.Fatal("invalid viewport")
	}
	if strings.Contains(m.View(), "\x1b") {
		t.Fatal("untrusted terminal control sequence rendered")
	}
}
