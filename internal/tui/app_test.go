package tui

import (
	"context"
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
	"strings"
	"testing"
)

func TestQuitWaitsForApply(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := false
	m := newApp(ctx, Session{Apply: func(ctx context.Context, _ []syncer.Track, _ syncer.Plan, _ map[string]bool) error {
		<-ctx.Done()
		finished = true
		return ctx.Err()
	}})
	m.cancel = cancel
	m.stage = "review"
	m.review = newModel(syncer.Plan{Add: []syncer.Track{{ID: "x"}}}, "card")
	m.review.confirm = true
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(appModel)
	next, quit := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = next.(appModel)
	if quit != nil || !m.stopping {
		t.Fatal("quit exited before operation completion")
	}
	msg := cmd()
	if !finished {
		t.Fatal("operation did not finish")
	}
	m.pending.Wait()
	_, quit = m.Update(msg)
	if quit == nil {
		t.Fatal("did not exit after operation completed")
	}
}
func TestInitialSizeTransferred(t *testing.T) {
	m := newApp(context.Background(), Session{Format: "{song_name}"})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 15})
	m = next.(appModel)
	next, _ = m.Update(loadedMsg{tracks: []syncer.Track{{ID: "a", Title: "Song", Suffix: "mp3"}, {ID: "b", Title: "Song", Suffix: "mp3"}}})
	m = next.(appModel)
	if m.chooser.height != 3 {
		t.Fatal("chooser lost initial size")
	}
	next, _ = m.Update(plannedMsg{})
	m = next.(appModel)
	if m.review.height != 5 {
		t.Fatal("review lost initial size")
	}
}
func TestHomeBeforeLoading(t *testing.T) {
	calls := 0
	m := newApp(context.Background(), Session{Load: func(context.Context) ([]syncer.Track, error) { calls++; return nil, errors.New("offline") }})
	if m.Init() != nil || calls != 0 || !strings.Contains(m.View(), "HOME") {
		t.Fatal("work started before home")
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(appModel)
	if cmd == nil || m.stage != "loading" {
		t.Fatal("load should be asynchronous")
	}
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(appModel)
	if calls != 1 || m.stage != "error" || !strings.Contains(m.View(), "offline") {
		t.Fatal("load error escaped TUI")
	}
}
func TestAppChooseThenConfirm(t *testing.T) {
	applied := false
	tracks := []syncer.Track{{ID: "a", Title: "Song", Suffix: "flac"}, {ID: "b", Title: "Song", Suffix: "flac"}}
	m := newApp(context.Background(), Session{Format: "{song_name}", Preview: func(_ context.Context, got []syncer.Track) (syncer.Plan, error) {
		if len(got) != 1 || got[0].ID != "b" {
			t.Fatal("wrong version")
		}
		return syncer.Plan{Add: got, Paths: map[string]string{"b": "Song.flac"}}, nil
	}, Apply: func(_ context.Context, got []syncer.Track, p syncer.Plan, s map[string]bool) error {
		applied = true
		if !s[syncer.AddKey("b")] {
			t.Fatal("selection lost")
		}
		return nil
	}})
	next, _ := m.Update(loadedMsg{tracks: tracks})
	m = next.(appModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(appModel)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(appModel)
	next, _ = m.Update(cmd())
	m = next.(appModel)
	if m.stage != "review" || applied {
		t.Fatal("applied before review")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(appModel)
	if applied {
		t.Fatal("enter bypassed confirmation")
	}
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m = next.(appModel)
	next, _ = m.Update(cmd())
	m = next.(appModel)
	if !applied || m.stage != "done" {
		t.Fatal("confirmed apply failed")
	}
}
