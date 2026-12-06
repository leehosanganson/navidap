package tui

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
	"testing"
)

func TestEscapeBackWithoutExit(t *testing.T) {
	for _, stage := range []string{"home", "choose", "review", "done", "error"} {
		m := newApp(context.Background(), Session{})
		m.stage = stage
		n, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
		if cmd != nil || n.(appModel).stage != "home" {
			t.Fatal(stage, "did not return home")
		}
	}
	m := newApp(context.Background(), Session{})
	m.stage = "review"
	m.review = newModel(syncer.Plan{Remove: []string{"old.flac"}}, "card")
	m.review.items[0].selected = true
	m.review.confirm = true
	n, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = n.(appModel)
	if cmd != nil || m.stage != "review" || m.review.confirm || !m.review.items[0].selected {
		t.Fatal("confirmation escape lost selections")
	}
}
func TestEscapeWaitsThenCanRetry(t *testing.T) {
	calls := 0
	m := newApp(context.Background(), Session{Load: func(ctx context.Context) ([]syncer.Track, error) { calls++; <-ctx.Done(); return nil, ctx.Err() }})
	n, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = n.(appModel)
	n, quit := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = n.(appModel)
	if quit != nil || !m.stopping {
		t.Fatal("escape bypassed pending work")
	}
	n, quit = m.Update(cmd())
	m = n.(appModel)
	m.pending.Wait()
	if quit != nil || m.stage != "home" || m.stopping || m.ctx.Err() != nil || calls != 1 {
		t.Fatal("cannot retry after cancel", m.stage, m.ctx.Err())
	}
	m.cancel()
}
