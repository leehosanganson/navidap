package syncer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTemplatesAndMigration(t *testing.T) {
	root := t.TempDir()
	f := &fakeSource{tracks: []Track{{ID: "x", Title: "My Song", Artist: "Singer", Suffix: "mp3", Size: 4}}}
	if _, err := run(t, root, f, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, manifestName))
	if err != nil {
		t.Fatal(err)
	}
	var legacy manifest
	if err = json.Unmarshal(data, &legacy); err != nil {
		t.Fatal(err)
	}
	legacy.Version = 1
	data, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, manifestName), data, 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{FilenameFormat: "{song_name}"}
	p, err := Sync(context.Background(), root, "server/user/playlist", f.tracks, f, opts)
	if err != nil || len(p.Rename) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	opts.Apply = true
	if _, err = Sync(context.Background(), root, "server/user/playlist", f.tracks, f, opts); err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 {
		t.Fatal("rename downloaded song")
	}
	if _, err = os.Stat(filepath.Join(root, "My Song.mp3")); err != nil {
		t.Fatal(err)
	}
	if _, err = Sync(context.Background(), root, "server/user/playlist", f.tracks, f, opts); err != nil {
		t.Fatal(err)
	}
}
func TestSelectedChanges(t *testing.T) {
	root := t.TempDir()
	f := &fakeSource{tracks: []Track{{ID: "old", Suffix: "mp3", Size: 4}}}
	if _, err := run(t, root, f, true); err != nil {
		t.Fatal(err)
	}
	f.tracks = []Track{{ID: "a", Suffix: "mp3", Size: 4}, {ID: "b", Suffix: "mp3", Size: 4}}
	p, err := Sync(context.Background(), root, "server/user/playlist", f.tracks, f, Options{Apply: true, Selection: map[string]bool{AddKey("a"): true}})
	if err != nil || len(p.Add) != 1 || len(p.Remove) != 0 || f.calls != 2 {
		t.Fatalf("%+v %v", p, err)
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 3 {
		t.Fatal("unchecked removal was applied")
	}
}
func TestUnrelatedCaseCollisions(t *testing.T) {
	for _, rename := range []bool{false, true} {
		t.Run(fmtBool(rename), func(t *testing.T) {
			root := t.TempDir()
			f := &fakeSource{tracks: []Track{{ID: "x", Title: "Song", Suffix: "mp3", Size: 4}}}
			if rename {
				if _, err := run(t, root, f, true); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "song.mp3"), []byte("mine"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Sync(context.Background(), root, "server/user/playlist", f.tracks, f, Options{Apply: true, FilenameFormat: "{song_name}"}); err == nil {
				t.Fatal("unrelated case collision accepted")
			}
			data, err := os.ReadFile(filepath.Join(root, "song.mp3"))
			if err != nil || string(data) != "mine" {
				t.Fatal("unrelated file changed")
			}
		})
	}
}
func fmtBool(b bool) string {
	if b {
		return "rename"
	}
	return "add"
}
func TestChangedPlanRejected(t *testing.T) {
	root := t.TempDir()
	f := &fakeSource{tracks: []Track{{ID: "x", Title: "Song", Suffix: "mp3", Size: 4}}}
	p, err := run(t, root, f, false)
	if err != nil {
		t.Fatal(err)
	}
	// The file appeared after preview, changing an addition into a keep.
	if _, err = run(t, root, f, true); err != nil {
		t.Fatal(err)
	}
	if _, err = Sync(context.Background(), root, "server/user/playlist", f.tracks, f, Options{Apply: true, ExpectedPlan: p.Fingerprint()}); err == nil {
		t.Fatal("changed plan accepted")
	}
}
func TestSelectedRenameRepair(t *testing.T) {
	for _, selectRename := range []bool{false, true} {
		t.Run(fmtBool(selectRename), func(t *testing.T) {
			root := t.TempDir()
			f := &fakeSource{tracks: []Track{{ID: "x", Title: "Song", Suffix: "mp3", Size: 4}}}
			if _, err := run(t, root, f, true); err != nil {
				t.Fatal(err)
			}
			hashed, _ := filename(f.tracks[0])
			if err := os.WriteFile(filepath.Join(root, hashed), []byte("bad"), 0600); err != nil {
				t.Fatal(err)
			}
			opts := Options{Apply: true, FilenameFormat: "{song_name}", Selection: map[string]bool{AddKey("x"): true, RenameKey("x"): selectRename}}
			if _, err := Sync(context.Background(), root, "server/user/playlist", f.tracks, f, opts); err != nil {
				t.Fatal(err)
			}
			path := hashed
			if selectRename {
				path = "Song.mp3"
			}
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil || string(data) != "song" || f.calls != 2 {
				t.Fatalf("repair/rename failed %q %v", data, err)
			}
		})
	}
}
func TestFilenameSafety(t *testing.T) {
	if got, err := formattedFilename(Track{ID: "x", Title: "../bad:name", Suffix: "flac"}, "{song_name}"); err != nil || got != "_bad_name.flac" {
		t.Fatalf("%q %v", got, err)
	}
	if err := ValidateFormat("{unknown}"); err == nil {
		t.Fatal("unknown placeholder accepted")
	}
	root := t.TempDir()
	tracks := []Track{{ID: "a", Title: "Same", Suffix: "mp3"}, {ID: "b", Title: "same", Suffix: "mp3"}}
	if _, err := Sync(context.Background(), root, "source", tracks, &fakeSource{}, Options{FilenameFormat: "{song_name}"}); err == nil {
		t.Fatal("case-insensitive collision accepted")
	}
}
