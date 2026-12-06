package tui

import (
	"context"
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func TestDestinationEditing(t *testing.T) {
	got := ""
	m := newApp(context.Background(), Session{Destination: "/old", SetDestination: func(s string) error { got = s; return nil }})
	send := func(k tea.KeyMsg) { n, _ := m.Update(k); m = n.(appModel) }
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	send(tea.KeyMsg{Type: tea.KeyCtrlU})
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/音楽/q")})
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if got != "/音楽/q" || m.session.Destination != got || m.stage != "home" {
		t.Fatal("destination was not propagated", got, m.session.Destination, m.stage)
	}
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	send(tea.KeyMsg{Type: tea.KeyCtrlU})
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if m.session.Destination != got || m.stage != "home" {
		t.Fatal("discard lost destination")
	}
}

func TestDestinationEditorValidationAndQuit(t *testing.T) {
	calls := 0
	m := newApp(context.Background(), Session{Destination: "/old", SetDestination: func(string) error { calls++; return errors.New("cannot use destination") }})
	send := func(k tea.KeyMsg) tea.Cmd { n, cmd := m.Update(k); m = n.(appModel); return cmd }
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	send(tea.KeyMsg{Type: tea.KeyCtrlU})
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if calls != 0 || m.stage != "destination" || m.destinationError == "" {
		t.Fatal("blank input accepted")
	}
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/音楽")})
	send(tea.KeyMsg{Type: tea.KeyBackspace})
	if m.destinationInput != "/音" {
		t.Fatal("backspace split Unicode", m.destinationInput)
	}
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if calls != 1 || m.stage != "destination" || m.session.Destination != "/old" || m.destinationError != "cannot use destination" {
		t.Fatal("callback error was ignored")
	}
	cmd := send(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("Ctrl+C did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("Ctrl+C did not return quit message")
	}
}
