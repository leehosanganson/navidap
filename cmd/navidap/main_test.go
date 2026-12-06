package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"sync", "--help"}} {
		var out strings.Builder
		if err := run(context.Background(), args, &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "navidap sync") || !strings.Contains(out.String(), "--init") {
			t.Fatalf("missing command help: %s", out.String())
		}
	}
}
func TestApplyRequiresSyncCommand(t *testing.T) {
	if err := run(context.Background(), []string{"--apply"}, &strings.Builder{}); err == nil || !strings.Contains(err.Error(), "sync") {
		t.Fatalf("expected sync command guidance: %v", err)
	}
}
func TestTerminalOutputSanitized(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("NAVIDROME_USERNAME", "a")
	t.Setenv("NAVIDROME_PASSWORD", "test")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"subsonic-response":{"status":"ok","playlist":{"id":"p","name":"DAP\u001b[2J","songCount":1,"entry":[{"id":"x","title":"Song\u001b[2J","suffix":"mp3","size":4}]}}}`)
	}))
	defer server.Close()
	t.Setenv("NAVIDROME_URL", server.URL)
	var out strings.Builder
	if err := run(context.Background(), []string{"sync", "--dest", t.TempDir(), "--playlist-id", "p"}, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Fatal("terminal escape emitted")
	}
}
func TestCLIEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	downloads := 0
	removed := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/getPlaylists.view":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","playlists":{"playlist":[{"id":"p","name":"DAP"}]}}}`)
		case "/rest/getPlaylist.view":
			entries := `[{"id":"one","title":"Song","suffix":"flac","size":4}]`
			count := 1
			if removed {
				entries = `[]`
				count = 0
			}
			fmt.Fprintf(w, `{"subsonic-response":{"status":"ok","playlist":{"id":"p","name":"DAP","songCount":%d,"entry":%s}}}`, count, entries)
		case "/rest/download.view":
			downloads++
			w.Header().Set("Content-Type", "audio/flac")
			fmt.Fprint(w, "song")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("NAVIDROME_URL", server.URL)
	t.Setenv("NAVIDROME_USERNAME", "alice")
	t.Setenv("NAVIDROME_PASSWORD", "secret")
	root := t.TempDir()
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := run(context.Background(), []string{"--config", configPath, "--init"}, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"server":"https://wrong.invalid","username":"wrong","destination":%q,"filename_format":"{song_name}"}`, root)
	if err := os.WriteFile(configPath, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"sync", "--config", configPath}
	var out strings.Builder
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if downloads != 0 || !strings.Contains(out.String(), "Add: 1") {
		t.Fatal("preview downloaded audio or omitted plan")
	}
	args = append(args, "--apply")
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if downloads != 1 {
		t.Fatal("unchanged song downloaded again")
	}
	if _, err := os.Stat(filepath.Join(root, "Song.flac")); err != nil {
		t.Fatal("default title filename not created", err)
	}
	if err := run(context.Background(), append(args, "--filename-format", "{song_name} renamed"), &out); err != nil {
		t.Fatal(err)
	}
	if downloads != 1 {
		t.Fatal("rename downloaded unchanged song")
	}
	if _, err := os.Stat(filepath.Join(root, "Song renamed.flac")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "personal.mp3"), []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	removed = true
	if err := run(context.Background(), args, &out); err == nil {
		t.Fatal("empty playlist removed files without consent")
	}
	args = append(args, "--allow-empty")
	if err := run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "personal.mp3")); err != nil {
		t.Fatal("unmanaged file lost")
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		t.Fatalf("expected manifest and personal file, got %v", entries)
	}
}
