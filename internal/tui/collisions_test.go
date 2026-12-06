package tui

import (
	"context"
	"errors"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
	"strings"
	"testing"
)

func TestCollisionChoice(t *testing.T) {
	tracks := []syncer.Track{{ID: "a", Title: "Song", Artist: "Artist", Album: "First", Suffix: "flac"}, {ID: "b", Title: "Song", Artist: "Artist", Album: "Second", Suffix: "flac"}}
	groups, err := syncer.Collisions(tracks, "{song_name}")
	if err != nil || len(groups) != 1 {
		t.Fatal(groups, err)
	}
	m := newCollisionModel(groups)
	if m.accepted || len(m.choices) != 0 {
		t.Fatal("version chosen without user input")
	}
	if !strings.Contains(m.View(), "Second") {
		t.Fatal("albums not visible")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(collisionModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(collisionModel)
	if !m.accepted || m.choices["Song.flac"] != "b" {
		t.Fatal("wrong choice")
	}
	m = newCollisionModel(groups)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(collisionModel).accepted {
		t.Fatal("cancel accepted")
	}
}
func TestResolvedTracksAndPartialCancellation(t *testing.T) {
	tracks := []syncer.Track{{ID: "a", Title: "Song", Suffix: "flac"}, {ID: "b", Title: "Song", Suffix: "flac"}, {ID: "c", Title: "Other", Suffix: "flac"}, {ID: "d", Title: "Other", Suffix: "flac"}, {ID: "e", Title: "Unique", Suffix: "mp3"}}
	for _, cancel := range []bool{false, true} {
		filtered, ok, err := resolveCollisions(tracks, "{song_name}", func(m collisionModel) (tea.Model, error) {
			next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
			m = next.(collisionModel)
			next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = next.(collisionModel)
			if m.accepted || m.group != 1 {
				t.Fatal("accepted incomplete choices")
			}
			k := tea.KeyEnter
			if cancel {
				k = tea.KeyEsc
			}
			next, _ = m.Update(tea.KeyMsg{Type: k})
			return next, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if cancel {
			if ok || filtered != nil {
				t.Fatal("partial choices escaped cancellation")
			}
			continue
		}
		if !ok || len(filtered) != 3 || filtered[0].ID != "b" || filtered[1].ID != "c" || filtered[2].ID != "e" {
			t.Fatalf("wrong filtered snapshot: %+v", filtered)
		}
	}
	for _, failure := range []error{context.Canceled, errors.New("terminal failed")} {
		filtered, ok, err := resolveCollisions(tracks, "{song_name}", func(m collisionModel) (tea.Model, error) { return nil, failure })
		if !errors.Is(err, failure) || ok || filtered != nil {
			t.Fatal("runner error ignored")
		}
	}
}
func TestSanitizedAndShortenedCollisions(t *testing.T) {
	for _, titles := range [][2]string{{"bad:name", "bad?name"}, {strings.Repeat("x", 190) + "a", strings.Repeat("x", 190) + "b"}} {
		groups, err := syncer.Collisions([]syncer.Track{{ID: "a", Title: titles[0], Suffix: "mp3"}, {ID: "b", Title: titles[1], Suffix: "mp3"}}, "{song_name}")
		if err != nil || len(groups) != 1 {
			t.Fatalf("generated-name collision not detected: %+v %v", groups, err)
		}
	}
}
func TestCollisionGrouping(t *testing.T) {
	tracks := []syncer.Track{{ID: "a", Title: "Song", Suffix: "flac"}, {ID: "a", Title: "Song", Suffix: "flac"}, {ID: "b", Title: "song", Suffix: "flac"}, {ID: "c", Title: "Other", Suffix: "mp3"}}
	groups, err := syncer.Collisions(tracks, "{song_name}")
	if err != nil || len(groups) != 1 || len(groups[0].Tracks) != 2 {
		t.Fatal(groups, err)
	}
	groups, err = syncer.Collisions(tracks, "{song_name} - {id}")
	if err != nil || len(groups) != 0 {
		t.Fatal(groups, err)
	}
}
