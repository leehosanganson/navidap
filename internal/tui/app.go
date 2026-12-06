package tui

import (
	"context"
	"io"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/leehosanganson/navidap/internal/syncer"
)

// Session separates the terminal lifecycle from playlist loading and card operations.
type Session struct {
	Destination, Format string
	SetDestination      func(string) error
	Load                func(context.Context) ([]syncer.Track, error)
	Preview             func(context.Context, []syncer.Track) (syncer.Plan, error)
	Apply               func(context.Context, []syncer.Track, syncer.Plan, map[string]bool) error
}
type loadedMsg struct {
	tracks []syncer.Track
	err    error
}
type plannedMsg struct {
	plan syncer.Plan
	err  error
}
type appliedMsg struct{ err error }
type appModel struct {
	ctx                           context.Context
	parent                        context.Context
	returning                     bool
	session                       Session
	stage                         string
	tracks                        []syncer.Track
	chooser                       collisionModel
	review                        model
	plan                          syncer.Plan
	err                           error
	cancel                        context.CancelFunc
	pending                       *sync.WaitGroup
	size                          tea.WindowSizeMsg
	stopping                      bool
	destinationInput              string
	destinationError              string
	cardEntries                   []string
	cardPath, cardRoot, cardError string
	cardCursor                    int
}

func newApp(ctx context.Context, s Session) appModel {
	work, cancel := context.WithCancel(ctx)
	return appModel{ctx: work, parent: ctx, cancel: cancel, session: s, stage: "home", pending: &sync.WaitGroup{}}
}
func (m appModel) Init() tea.Cmd { return nil }
func (m appModel) operation(cmd tea.Cmd) tea.Cmd {
	m.pending.Add(1)
	result := make(chan tea.Msg, 1)
	go func() { defer m.pending.Done(); result <- cmd() }()
	return func() tea.Msg { return <-result }
}
func (m appModel) preview() tea.Cmd {
	return m.operation(func() tea.Msg { p, err := m.session.Preview(m.ctx, m.tracks); return plannedMsg{p, err} })
}
func (m appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.stopping {
		if k, ok := msg.(tea.KeyMsg); ok {
			if k.String() == "q" || k.String() == "ctrl+c" {
				m.returning = false
			}
			return m, nil
		}
		switch msg.(type) {
		case loadedMsg, plannedMsg, appliedMsg, cardListMsg:
			if m.returning {
				m.ctx, m.cancel = context.WithCancel(m.parent)
				m.stopping = false
				m.returning = false
				m.stage = "home"
				m.err = nil
				return m, nil
			}
			return m, tea.Quit
		}
		return m, nil
	}
	if k, ok := msg.(tea.KeyMsg); ok {
		key := k.String()
		if m.stage == "cards" {
			return m.updateCards(k)
		}
		if m.stage == "home" && key == "c" {
			m.cardRoot = ""
			m.cardPath = ""
			m.stage = "cards-loading"
			return m, m.cardOperation("", false)
		}
		if m.stage == "destination" {
			switch key {
			case "ctrl+c":
				return m, tea.Quit
			case "esc":
				m.stage = "home"
			case "ctrl+u":
				m.destinationInput = ""
			case "backspace", "ctrl+h":
				r := []rune(m.destinationInput)
				if len(r) > 0 {
					m.destinationInput = string(r[:len(r)-1])
				}
			case "enter":
				if strings.TrimSpace(m.destinationInput) == "" {
					m.destinationError = "Destination cannot be empty."
					return m, nil
				}
				if m.session.SetDestination != nil {
					if err := m.session.SetDestination(m.destinationInput); err != nil {
						m.destinationError = clean(err.Error())
						return m, nil
					}
				}
				m.session.Destination = m.destinationInput
				m.stage = "home"
			default:
				if k.Type == tea.KeyRunes {
					m.destinationInput += clean(string(k.Runes))
				}
				if k.Type == tea.KeySpace {
					m.destinationInput += " "
				}
			}
			return m, nil
		}
		if m.stage == "home" && key == "d" {
			m.destinationInput = m.session.Destination
			m.destinationError = ""
			m.stage = "destination"
			return m, nil
		}
		if key == "esc" {
			if m.stage == "review" && m.review.confirm {
				m.review.confirm = false
				return m, nil
			}
			switch m.stage {
			case "loading", "planning", "applying", "cards-loading":
				m.stopping = true
				m.returning = true
				if m.cancel != nil {
					m.cancel()
				}
				return m, nil
			}
			m.stage = "home"
			m.err = nil
			return m, nil
		}
		if key == "q" || key == "ctrl+c" {
			if m.stage == "applying" || m.stage == "loading" || m.stage == "planning" || m.stage == "cards-loading" {
				m.stopping = true
				if m.cancel != nil {
					m.cancel()
				}
				return m, nil
			}
			return m, tea.Quit
		}
		if m.stage == "home" && key == "enter" {
			m.stage = "loading"
			return m, m.operation(func() tea.Msg { tracks, err := m.session.Load(m.ctx); return loadedMsg{tracks, err} })
		}
	}

	switch msg := msg.(type) {
	case cardListMsg:
		m.cardEntries = msg.entries
		m.cardPath = msg.path
		m.cardCursor = 0
		m.cardError = ""
		if msg.err != nil {
			m.cardError = clean(msg.err.Error())
		}
		m.stage = "cards"
		return m, nil
	case tea.WindowSizeMsg:
		m.size = msg
	case loadedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.stage = "error"
			return m, nil
		}
		m.tracks = msg.tracks
		groups, err := syncer.Collisions(m.tracks, m.session.Format)
		if err != nil {
			m.err = err
			m.stage = "error"
			return m, nil
		}
		if len(groups) > 0 {
			m.chooser = newCollisionModel(groups)
			if m.size.Height > 0 {
				next, _ := m.chooser.Update(m.size)
				m.chooser = next.(collisionModel)
			}
			m.stage = "choose"
			return m, nil
		}
		m.stage = "planning"
		return m, m.preview()
	case plannedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.stage = "error"
			return m, nil
		}
		m.plan = msg.plan
		m.review = newModel(msg.plan, m.session.Destination, m.tracks...)
		if m.size.Height > 0 {
			next, _ := m.review.Update(m.size)
			m.review = next.(model)
		}
		m.stage = "review"
		return m, nil
	case appliedMsg:
		if msg.err != nil {
			m.err = msg.err
			m.stage = "error"
		} else {
			m.stage = "done"
		}
		return m, nil
	}
	if m.stage == "choose" {
		next, cmd := m.chooser.Update(msg)
		m.chooser = next.(collisionModel)
		if m.chooser.accepted {
			m.tracks = filterChoices(m.tracks, m.chooser.groups, m.chooser.choices)
			m.stage = "planning"
			return m, m.preview()
		}
		return m, cmd
	}
	if m.stage == "review" {
		next, cmd := m.review.Update(msg)
		m.review = next.(model)
		if m.review.accepted {
			selected := map[string]bool{}
			for _, it := range m.review.items {
				selected[it.key] = it.selected
			}
			m.stage = "applying"
			return m, m.operation(func() tea.Msg { return appliedMsg{m.session.Apply(m.ctx, m.tracks, m.plan, selected)} })
		}
		return m, cmd
	}
	return m, nil
}
func (m appModel) View() string {
	w, h := dimensions(m.size.Width, m.size.Height)
	if m.stopping {
		return frame(w, h, "STOPPING", "Waiting for active work to stop safely", []string{"", warning.Render(" Waiting for the current operation to stop safely."), "", " Completed changes are kept. Please leave the card connected."}, "Waiting for safe shutdown...")
	}
	switch m.stage {
	case "cards":
		return m.cardsView()
	case "cards-loading":
		return frame(w, h, "FINDING FOLDERS", "Read only / no card changes", []string{" Reading mounted volumes and folders..."}, "esc home | q quit safely")
	case "destination":
		return frame(w, h, "DESTINATION", "Session only / saved config stays unchanged", []string{" Enter an existing folder path:", "", " > " + fit(m.destinationInput, max(1, w-4)) + "_", "", warning.Render(" " + m.destinationError), "", " Ctrl+U clears the field. Backspace deletes.", " Paths are literal: ~ and $VAR are not expanded."}, "enter use path | esc back | ctrl+c quit")
	case "home":
		left := []string{"", accent.Render(" Playlist / SD card"), "", " Browse songs by artist, album, and year.", " Review transfers before writing to the card.", "", detail(" CARD", m.session.Destination, w/2), detail(" NAMES", m.session.Format, w/2)}
		right := []string{muted.Render(" THE ROUTE"), "", " 01  Load your playlist", " 02  Choose duplicate versions", " 03  Review adds and removals", " 04  Confirm and sync", "", accent.Render(" Nothing changes without confirmation.")}
		return frame(w, h, "HOME", "Playlist to pocket / incremental SD-card sync", splitBody(left, right, w), "enter review  c cards  d path  q quit")
	case "choose":
		return m.chooser.View()
	case "review":
		return m.review.View()
	case "loading":
		return frame(w, h, "LOADING PLAYLIST", "Navidrome / read only", []string{"", accent.Render(" Connecting to your music library..."), "", " Your card is unchanged."}, "esc home | q quit safely")
	case "planning":
		return frame(w, h, "CHECKING CARD", "Local inventory / read only", []string{"", accent.Render(" Comparing playlist and card..."), "", " Preparing additions, renames, and removals."}, "esc home | q quit safely")
	case "applying":
		return frame(w, h, "SYNCING", "Applying your confirmed selection", []string{"", accent.Render(" Transferring changes to your card..."), "", " Additions finish before removals begin.", " Completed songs are checkpointed.", "", warning.Render(" Keep the card connected until sync stops.")}, "q stop safely / completed changes are kept")
	case "done":
		return frame(w, h, "COMPLETE", "Your selected changes are applied", []string{"", accent.Render(" Sync complete."), "", detail(" CARD", m.session.Destination, w), "", " Safely eject the card through your operating system."}, "esc home | q exit")
	case "error":
		return frame(w, h, "ERROR", "Sync could not continue", []string{"", warning.Render(" " + clean(m.err.Error())), "", " Review the message and configuration before trying again.", " Completed changes, if any, are kept."}, "esc home | q exit")
	}
	return frame(w, h, "NAVIDAP", "", nil, "q quit")
}
func Run(ctx context.Context, s Session, in io.Reader, out io.Writer) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	m := newApp(ctx, s)
	final, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out), tea.WithAltScreen()).Run()
	cancel()
	m.pending.Wait()
	if err != nil {
		return err
	}
	return final.(appModel).err
}
