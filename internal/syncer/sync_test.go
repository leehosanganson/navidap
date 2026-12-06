package syncer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type fakeSource struct {
	tracks []Track
	calls  int
	fail   bool
}

func (f *fakeSource) Download(_ context.Context, _ string, w io.Writer) error {
	f.calls++
	if f.fail {
		return errors.New("offline")
	}
	_, err := io.WriteString(w, "song")
	return err
}
func run(t *testing.T, root string, f *fakeSource, apply bool) (Plan, error) {
	t.Helper()
	return Sync(context.Background(), root, "server/user/playlist", f.tracks, f, Options{Apply: apply})
}
func TestIncrementalSync(t *testing.T) {
	root := t.TempDir()
	f := &fakeSource{tracks: []Track{{ID: "one", Title: "First", Suffix: "flac", Size: 4}, {ID: "two", Suffix: "mp3", Size: 4}}}
	p, err := run(t, root, f, false)
	if err != nil || len(p.Add) != 2 || f.calls != 0 {
		t.Fatalf("preview: %+v %v", p, err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Fatal("preview wrote files")
	}
	if _, err = run(t, root, f, true); err != nil {
		t.Fatal(err)
	}
	if _, err = run(t, root, f, true); err != nil || f.calls != 2 {
		t.Fatalf("unchanged files downloaded: %d %v", f.calls, err)
	}
	if err = os.WriteFile(filepath.Join(root, "personal.mp3"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	f.tracks = f.tracks[1:]
	p, err = run(t, root, f, true)
	if err != nil || len(p.Remove) != 1 {
		t.Fatalf("remove: %+v %v", p, err)
	}
	if _, err = os.Stat(filepath.Join(root, "personal.mp3")); err != nil {
		t.Fatal("unmanaged file removed")
	}
	f.tracks = nil
	if _, err = run(t, root, f, true); err == nil {
		t.Fatal("empty playlist accepted")
	}
}
func TestFailedDownloadDoesNotRemoveOldSongs(t *testing.T) {
	root := t.TempDir()
	f := &fakeSource{tracks: []Track{{ID: "old", Suffix: "mp3", Size: 4}}}
	if _, err := run(t, root, f, true); err != nil {
		t.Fatal(err)
	}
	old, _ := os.ReadFile(filepath.Join(root, manifestName))
	f.tracks = []Track{{ID: "new", Suffix: "mp3", Size: 4}}
	f.fail = true
	if _, err := run(t, root, f, true); err == nil {
		t.Fatal("expected failure")
	}
	now, _ := os.ReadFile(filepath.Join(root, manifestName))
	if string(old) != string(now) {
		t.Fatal("manifest changed on failed download")
	}
	f.fail = false
	f.tracks = []Track{{ID: "old", Suffix: "mp3", Size: 4}}
	p, err := run(t, root, f, false)
	if err != nil || len(p.Add) != 0 {
		t.Fatal("old song lost", err)
	}
}
func TestMissingManifestBindings(t *testing.T) {
	for _, fields := range []string{`{"files":{}}`, `{"version":null,"source":null,"files":{}}`, `{"version":1,"files":{}}`, `{"source":"server/user/playlist","files":{}}`} {
		t.Run(fields, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, manifestName), []byte(fields), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := run(t, root, &fakeSource{}, true); err == nil {
				t.Fatal("accepted manifest without stored binding")
			}
		})
	}
}

type downloadFunc func(context.Context, string, io.Writer) error

func (f downloadFunc) Download(ctx context.Context, id string, w io.Writer) error {
	return f(ctx, id, w)
}
func TestRecoveryAndOwnership(t *testing.T) {
	for _, mode := range []string{"missing", "changed size", "symlink", "untracked collision"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			track := Track{ID: "x", Suffix: "mp3", Size: 4}
			f := &fakeSource{tracks: []Track{track}}
			path, _ := filename(track)
			full := filepath.Join(root, path)
			if mode != "untracked collision" {
				if _, err := run(t, root, f, true); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "missing":
				if err := os.Remove(full); err != nil {
					t.Fatal(err)
				}
			case "changed size":
				if err := os.WriteFile(full, []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				if err := os.Remove(full); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), full); err != nil {
					t.Fatal(err)
				}
			case "untracked collision":
				if err := os.WriteFile(full, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := run(t, root, f, true)
			if mode == "symlink" || mode == "untracked collision" {
				if err == nil {
					t.Fatal("unsafe destination accepted")
				}
				return
			}
			if err != nil || f.calls != 2 {
				t.Fatalf("repair failed: calls=%d err=%v", f.calls, err)
			}
		})
	}
}
func TestCancellationResumesCheckpoints(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tracks := []Track{{ID: "a", Suffix: "mp3", Size: 4}, {ID: "b", Suffix: "mp3", Size: 4}}
	source := downloadFunc(func(_ context.Context, id string, w io.Writer) error {
		if id == "b" {
			cancel()
			return context.Canceled
		}
		_, err := io.WriteString(w, "song")
		return err
	})
	if _, err := Sync(ctx, root, "server/user/playlist", tracks, source, Options{Apply: true}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(root, manifestName))
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err = json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Files) != 1 {
		t.Fatal("completed song not checkpointed")
	}
	f := &fakeSource{tracks: tracks}
	p, err := run(t, root, f, true)
	if err != nil || f.calls != 1 || p.Keep != 1 {
		t.Fatalf("resume failed: %+v %v", p, err)
	}
}
func TestSafetyBoundaries(t *testing.T) {
	t.Run("source mismatch", func(t *testing.T) {
		root := t.TempDir()
		f := &fakeSource{tracks: []Track{{ID: "x", Suffix: "mp3", Size: 4}}}
		if _, err := run(t, root, f, true); err != nil {
			t.Fatal(err)
		}
		if _, err := Sync(context.Background(), root, "different", f.tracks, f, Options{Apply: true}); err == nil {
			t.Fatal("accepted different source")
		}
	})
	t.Run("symlink root", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(t.TempDir(), root); err != nil {
			t.Fatal(err)
		}
		if _, err := run(t, root, &fakeSource{}, true); err == nil {
			t.Fatal("accepted symlink")
		}
	})
	t.Run("invalid manifest", func(t *testing.T) {
		root := t.TempDir()
		os.WriteFile(filepath.Join(root, manifestName), []byte(`{"version":1,"source":"server/user/playlist","files":{"x":{"path":"../outside","size":4}}}`), 0600)
		if _, err := run(t, root, &fakeSource{}, true); err == nil {
			t.Fatal("accepted unsafe path")
		}
	})
}
