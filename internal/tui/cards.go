package tui

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type cardListMsg struct {
	entries []string
	path    string
	err     error
}

func mountPaths(r io.Reader) []string {
	paths := []string{}
	seen := map[string]bool{}
	s := bufio.NewScanner(r)
	for s.Scan() {
		f := strings.Fields(s.Text())
		if len(f) < 6 {
			continue
		}
		p := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(f[4])
		if !(strings.HasPrefix(p, "/media/") || strings.HasPrefix(p, "/run/media/") || strings.HasPrefix(p, "/mnt/")) {
			continue
		}
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths
}
func discoverCards() cardListMsg {
	switch runtime.GOOS {
	case "linux":
		f, err := os.Open("/proc/self/mountinfo")
		if err != nil {
			return cardListMsg{err: err}
		}
		defer f.Close()
		return cardListMsg{entries: mountPaths(f)}
	case "darwin":
		msg := readCardFolder("/Volumes", false)
		msg.path = ""
		return msg
	default:
		return cardListMsg{err: fmt.Errorf("automatic card discovery is unavailable here; use d for a manual path")}
	}
}
func realFolder(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("choose a real folder, not a symlink")
	}
	return nil
}
func readCardFolder(path string, prefer bool) cardListMsg {
	if err := realFolder(path); err != nil {
		return cardListMsg{path: path, err: err}
	}
	if prefer {
		p := filepath.Join(path, "Navidap")
		if realFolder(p) == nil {
			path = p
		}
	}
	entries, err := os.ReadDir(path)
	msg := cardListMsg{path: path, err: err}
	for _, entry := range entries {
		if entry.IsDir() && entry.Type()&os.ModeSymlink == 0 && !strings.HasPrefix(entry.Name(), ".") {
			msg.entries = append(msg.entries, filepath.Join(path, entry.Name()))
		}
	}
	return msg
}
func (m appModel) cardOperation(path string, prefer bool) tea.Cmd {
	return m.operation(func() tea.Msg {
		if path == "" {
			return discoverCards()
		}
		return readCardFolder(path, prefer)
	})
}
func (m appModel) updateCards(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if key == "esc" || key == "q" {
		m.stage = "home"
		return m, nil
	}
	if !interactiveFits(m.size.Width, m.size.Height) {
		return m, nil
	}
	switch key {
	case "up", "k":
		m.cardCursor = max(0, m.cardCursor-1)
	case "down", "j":
		m.cardCursor = min(max(0, len(m.cardEntries)-1), m.cardCursor+1)
	case "r":
		m.cardRoot = ""
		m.stage = "cards-loading"
		return m, m.cardOperation("", false)
	case "backspace", "left":
		if m.cardRoot == "" {
			return m, nil
		}
		path := ""
		if m.cardPath != "" && m.cardPath != m.cardRoot {
			path = filepath.Dir(m.cardPath)
		} else {
			m.cardRoot = ""
		}
		m.stage = "cards-loading"
		return m, m.cardOperation(path, false)
	case "enter", "right":
		if len(m.cardEntries) > 0 {
			path := m.cardEntries[m.cardCursor]
			prefer := m.cardRoot == ""
			if prefer {
				m.cardRoot = path
			}
			m.stage = "cards-loading"
			return m, m.cardOperation(path, prefer)
		}
	case "s":
		if m.cardPath == "" || m.cardRoot == "" {
			return m, nil
		}
		if err := realFolder(m.cardPath); err != nil {
			m.cardError = clean(err.Error())
			return m, nil
		}
		if m.session.SetDestination != nil {
			if err := m.session.SetDestination(m.cardPath); err != nil {
				m.cardError = clean(err.Error())
				return m, nil
			}
		}
		m.session.Destination = m.cardPath
		m.stage = "home"
	case "d":
		m.destinationInput = m.session.Destination
		m.destinationError = ""
		m.stage = "destination"
	}
	return m, nil
}
func (m appModel) cardsView() string {
	w, h := dimensions(m.size.Width, m.size.Height)
	subtitle := "Likely card mounts / confirm the device yourself"
	if m.cardPath != "" {
		subtitle = clean(m.cardPath)
	}
	body := []string{muted.Render(" Enter opens a folder. s uses the current folder."), warning.Render(" " + m.cardError)}
	if len(m.cardEntries) == 0 {
		body = append(body, " No folders found. r refreshes; d enters a path.")
	}
	height := max(1, h-9)
	start := max(0, m.cardCursor-height+1)
	end := min(len(m.cardEntries), start+height)
	for i := start; i < end; i++ {
		label := clean(m.cardEntries[i])
		if m.cardPath != "" {
			label = clean(filepath.Base(m.cardEntries[i])) + "/"
		}
		if i == m.cardCursor {
			label = focus.Render("> " + label)
		} else {
			label = "  " + label
		}
		body = append(body, label)
	}
	return frame(w, h, "SD CARD / DESTINATION", subtitle, body, "enter open  s use  d type  esc back")
}
