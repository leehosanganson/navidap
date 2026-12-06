package subsonic

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leehosanganson/navidap/internal/syncer"
)

func TestPlaylistAndDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		sum := md5.Sum([]byte("secret" + q.Get("s")))
		if q.Get("t") != hex.EncodeToString(sum[:]) || q.Get("u") != "alice" || q.Get("p") != "" || q.Get("s") == "" {
			t.Error("invalid token auth")
		}
		switch r.URL.Path {
		case "/music/rest/getPlaylists.view":
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","playlists":{"playlist":[{"id":"p1","name":"DAP"}]}}}`)
		case "/music/rest/getPlaylist.view":
			if q.Get("id") != "p1" {
				t.Error("wrong playlist")
			}
			fmt.Fprint(w, `{"subsonic-response":{"status":"ok","playlist":{"id":"p1","name":"DAP","songCount":1,"entry":[{"id":"t1","title":"Song","suffix":"flac","size":4}]}}}`)
		case "/music/rest/download.view":
			if q.Get("id") != "t1" {
				t.Error("wrong track")
			}
			w.Header().Set("Content-Type", "audio/flac")
			fmt.Fprint(w, "song")
		default:
			t.Error("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c, err := New(server.URL+"/music", "alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Playlist(context.Background(), "DAP", "")
	if err != nil || len(p.Tracks) != 1 || p.ID != "p1" {
		t.Fatalf("%+v %v", p, err)
	}
	var b strings.Builder
	if err = c.Download(context.Background(), "t1", &b); err != nil || b.String() != "song" {
		t.Fatalf("download: %q %v", b.String(), err)
	}
}
func TestMislabeledErrorPreservesOldSongs(t *testing.T) {
	for _, body := range []string{`<?xml version="1.0"?><subsonic-response status="failed"/>`, `  {"subsonic-response":{"status":"failed"}}`, `<html>Bad gateway</html>`} {
		t.Run(body, func(t *testing.T) {
			bad := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				if bad {
					fmt.Fprint(w, body)
				} else {
					fmt.Fprint(w, "song")
				}
			}))
			defer server.Close()
			c, _ := New(server.URL, "a", "secret")
			root := t.TempDir()
			old := []syncer.Track{{ID: "old", Suffix: "mp3", Size: 4}}
			if _, err := syncer.Sync(context.Background(), root, c.Source("p"), old, c, syncer.Options{Apply: true}); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(filepath.Join(root, ".navidap.json"))
			if err != nil {
				t.Fatal(err)
			}
			bad = true
			if _, err = syncer.Sync(context.Background(), root, c.Source("p"), []syncer.Track{{ID: "new", Suffix: "mp3", Size: 0}}, c, syncer.Options{Apply: true}); err == nil {
				t.Fatal("accepted mislabeled error")
			}
			after, _ := os.ReadFile(filepath.Join(root, ".navidap.json"))
			if string(before) != string(after) {
				t.Fatal("manifest changed after server error")
			}
			entries, _ := os.ReadDir(root)
			if len(entries) != 2 {
				t.Fatal("old song removed or error file committed")
			}
		})
	}
}
func TestRejectErrorsAndIncompletePlaylist(t *testing.T) {
	for _, body := range []string{`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong password"}}}`, `{"subsonic-response":{"status":"ok","playlist":{"id":"p1","name":"DAP","songCount":2,"entry":[]}}}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		c, _ := New(server.URL, "a", "secret")
		if _, err := c.Playlist(context.Background(), "DAP", "p1"); err == nil {
			t.Error("accepted error or incomplete playlist")
		}
		server.Close()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprint(w, `<subsonic-response status="failed"/>`)
	}))
	defer server.Close()
	c, _ := New(server.URL, "a", "secret")
	if err := c.Download(context.Background(), "x", io.Discard); err == nil {
		t.Fatal("accepted XML as audio")
	}
}
