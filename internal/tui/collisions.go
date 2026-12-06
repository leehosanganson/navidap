package tui

import (
	"context"
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
	"io"
	"sort"
)

type collisionModel struct {
	groups                        []syncer.Collision
	group, cursor, offset, height int
	choices                       map[string]string
	width, screenHeight           int
	accepted                      bool
}

func newCollisionModel(groups []syncer.Collision) collisionModel {
	ordered := append([]syncer.Collision(nil), groups...)
	for i := range ordered {
		ordered[i].Tracks = append([]syncer.Track(nil), ordered[i].Tracks...)
		sort.SliceStable(ordered[i].Tracks, func(a, b int) bool { return musicOrder(ordered[i].Tracks[a], ordered[i].Tracks[b], 0) < 0 })
	}
	return collisionModel{groups: ordered, choices: map[string]string{}, height: 12, width: 88, screenHeight: 24}
}
func (m collisionModel) Init() tea.Cmd { return nil }
func (m collisionModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.screenHeight = msg.Height
		m.height = msg.Height - 12
		if m.height < 1 {
			m.height = 1
		}
	case tea.KeyMsg:
		k := msg.String()
		if k == "q" || k == "esc" || k == "ctrl+c" {
			return m, tea.Quit
		}
		if !interactiveFits(m.width, m.screenHeight) {
			return m, nil
		}
		if m.group >= len(m.groups) {
			return m, tea.Quit
		}
		g := m.groups[m.group]
		switch k {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(g.Tracks)-1 {
				m.cursor++
			}
		case "left", "pgup":
			m.cursor = max(0, m.cursor-m.height)
		case "right", "pgdown":
			m.cursor = min(len(g.Tracks)-1, m.cursor+m.height)
		case "enter":
			m.choices[g.Path] = g.Tracks[m.cursor].ID
			m.group++
			m.cursor = 0
			m.offset = 0
			if m.group == len(m.groups) {
				m.accepted = true
				return m, tea.Quit
			}
		}
	}
	return m, nil
}
func (m collisionModel) View() string {
	w, h := dimensions(m.width, m.screenHeight)
	if m.group >= len(m.groups) {
		return frame(w, h, "VERSIONS READY", "Opening sync review", nil, "q cancel")
	}
	g := m.groups[m.group]
	t := g.Tracks[m.cursor]
	left := []string{muted.Render(" VERSIONS  " + position(m.cursor, len(g.Tracks)))}
	start := max(0, m.cursor-m.height+1)
	end := min(len(g.Tracks), start+m.height)
	for i := start; i < end; i++ {
		track := g.Tracks[i]
		label := yearLabel(track.Year) + "  " + clean(track.Artist) + " / " + clean(track.Album)
		if i == m.cursor {
			label = focus.Render("> " + label)
		} else {
			label = "  " + label
		}
		left = append(left, label)
	}
	right := []string{accent.Render(" VERSION DETAILS"), "", detail(" SONG", t.Title, w/3), detail(" ARTIST", t.Artist, w/3), detail(" ALBUM", t.Album, w/3), detail(" YEAR", yearLabel(t.Year), w/3), detail(" ID", t.ID, w/3)}
	body := []string{detail(" FILE", g.Path, w), muted.Render(" Keep one version. The song-name filename stays unchanged."), ""}
	if w < 96 {
		left = append(left, "", detail(" ALBUM", t.Album, w), detail(" ID", t.ID, w))
	}
	body = append(body, splitBody(left, right, w)...)
	return frame(w, h, "CHOOSE ONE VERSION", fmt.Sprintf("Duplicate group %d of %d / No card changes yet", m.group+1, len(m.groups)), body, "j/k move | enter choose | q cancel")
}
func ResolveCollisions(ctx context.Context, tracks []syncer.Track, format string, in io.Reader, out io.Writer) ([]syncer.Track, bool, error) {
	return resolveCollisions(tracks, format, func(m collisionModel) (tea.Model, error) {
		return tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithAltScreen()).Run()
	})
}
func resolveCollisions(tracks []syncer.Track, format string, run func(collisionModel) (tea.Model, error)) ([]syncer.Track, bool, error) {
	groups, err := syncer.Collisions(tracks, format)
	if err != nil {
		return nil, false, err
	}
	if len(groups) == 0 {
		return tracks, true, nil
	}
	final, err := run(newCollisionModel(groups))
	if err != nil {
		return nil, false, err
	}
	m := final.(collisionModel)
	if !m.accepted {
		return nil, false, nil
	}
	return filterChoices(tracks, groups, m.choices), true, nil
}
func filterChoices(tracks []syncer.Track, groups []syncer.Collision, choices map[string]string) []syncer.Track {
	excluded := map[string]bool{}
	for _, g := range groups {
		for _, t := range g.Tracks {
			if t.ID != choices[g.Path] {
				excluded[t.ID] = true
			}
		}
	}
	filtered := []syncer.Track{}
	for _, t := range tracks {
		if !excluded[t.ID] {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
