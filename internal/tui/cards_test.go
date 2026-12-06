package tui

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMountedCardPaths(t *testing.T) {
	data := "1 0 8:1 / / rw - ext4 /dev/root rw\n2 1 8:2 / /media/me/ECHO\\040CARD rw - exfat /dev/sdb1 rw\n3 1 8:2 / /media/me/ECHO\\040CARD rw - exfat /dev/sdb1 rw\n4 1 8:3 / /run/media/me/SD rw - vfat /dev/mmcblk0p1 rw\n5 1 8:4 / /mnt/card rw - exfat /dev/sdc1 rw\n"
	paths := mountPaths(strings.NewReader(data))
	if len(paths) != 3 || paths[0] != "/media/me/ECHO CARD" {
		t.Fatal(paths)
	}
}
func TestCardFolderListing(t *testing.T) {
	root := t.TempDir()
	os.Mkdir(filepath.Join(root, "Navidap"), 0700)
	os.Mkdir(filepath.Join(root, "Music"), 0700)
	os.Symlink(t.TempDir(), filepath.Join(root, "link"))
	os.WriteFile(filepath.Join(root, "song.flac"), nil, 0600)
	msg := readCardFolder(root, true)
	if msg.err != nil || msg.path != filepath.Join(root, "Navidap") {
		t.Fatal(msg)
	}
	msg = readCardFolder(root, false)
	if len(msg.entries) != 2 {
		t.Fatal(msg.entries)
	}
}
func TestCardPickerAcceptAndCancel(t *testing.T) {
	root := t.TempDir()
	got := ""
	m := newApp(context.Background(), Session{Destination: "old", SetDestination: func(s string) error { got = s; return nil }})
	m.stage = "cards"
	m.cardPath = root
	m.cardRoot = root
	n, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = n.(appModel)
	if got != root || m.stage != "home" || m.session.Destination != root {
		t.Fatal("folder not accepted", got, m.stage)
	}
	m.stage = "cards"
	n, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = n.(appModel)
	if m.stage != "home" || m.session.Destination != root {
		t.Fatal("cancel changed destination")
	}
}

func TestCardDiscoveryStartsOnlyOnRequest(t *testing.T) {
	m := newApp(context.Background(), Session{})
	if m.Init() != nil {
		t.Fatal("discovery started at launch")
	}
	n, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = n.(appModel)
	if m.stage != "cards-loading" || cmd == nil {
		t.Fatal("discovery not asynchronous")
	}
	n, _ = m.Update(cmd())
	m = n.(appModel)
	m.pending.Wait()
	if m.stage != "cards" {
		t.Fatal("discovery did not return to picker")
	}
}
func TestCardPickerLayoutAndSmallGate(t *testing.T) {
	m := newApp(context.Background(), Session{Destination: "old"})
	m.stage = "cards"
	m.cardPath = t.TempDir()
	m.cardRoot = m.cardPath
	for i := 0; i < 40; i++ {
		m.cardEntries = append(m.cardEntries, filepath.Join(m.cardPath, strings.Repeat("音楽", 30)))
	}
	m.cardCursor = 39
	for _, size := range [][2]int{{120, 24}, {40, 14}, {20, 3}} {
		m.size = tea.WindowSizeMsg{Width: size[0], Height: size[1]}
		assertFits(t, m.View(), size[0], size[1])
	}
	n, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	m = n.(appModel)
	if m.session.Destination != "old" {
		t.Fatal("hidden selection accepted")
	}
}

func TestCardMountListCannotGoAboveVolumes(t *testing.T) {
	m := newApp(context.Background(), Session{})
	m.stage = "cards"
	m.cardPath = "/Volumes"
	m.cardEntries = []string{"/Volumes/SD"}
	for _, key := range []tea.KeyType{tea.KeyLeft, tea.KeyBackspace} {
		n, cmd := m.Update(tea.KeyMsg{Type: key})
		next := n.(appModel)
		if cmd != nil || next.stage != "cards" {
			t.Fatal("mount list navigated above volumes")
		}
	}
}
func TestCardParentAndMissingFolder(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "Music")
	os.Mkdir(child, 0700)
	m := newApp(context.Background(), Session{})
	m.stage = "cards"
	m.cardRoot = root
	m.cardPath = child
	n, cmd := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = n.(appModel)
	n, _ = m.Update(cmd())
	m = n.(appModel)
	if m.cardPath != root || m.cardRoot != root {
		t.Fatal("parent escaped volume", m.cardPath)
	}
	os.Remove(child)
	n, _ = m.Update(readCardFolder(child, false))
	m = n.(appModel)
	if m.cardError == "" {
		t.Fatal("missing folder not reported")
	}
	n, cmd = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = n.(appModel)
	if cmd == nil {
		t.Fatal("missing folder has no recovery")
	}
	n, _ = m.Update(cmd())
	m = n.(appModel)
	if m.cardPath != root {
		t.Fatal("missing folder parent recovery failed", m.cardPath)
	}
}
func TestQuitDuringCardLoadWaits(t *testing.T) {
	m := newApp(context.Background(), Session{})
	m.stage = "cards-loading"
	cmd := m.operation(func() tea.Msg { return cardListMsg{} })
	n, quit := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = n.(appModel)
	if quit != nil || !m.stopping {
		t.Fatal("quit bypassed active read")
	}
	_, quit = m.Update(cmd())
	m.pending.Wait()
	if quit == nil {
		t.Fatal("read completion did not quit")
	}
}
