package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDefaults(t *testing.T) {
	want := Config{Playlist: "DAP", FilenameFormat: "{song_name}"}
	if got := Defaults(); got != want {
		t.Fatalf("Defaults() = %+v, want %+v", got, want)
	}
}

func TestDefaultPath(t *testing.T) {
	root := t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("AppData", root)
	case "darwin", "ios":
		t.Setenv("HOME", root)
	default:
		t.Setenv("XDG_CONFIG_HOME", root)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "navidap", "config.json"); got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if _, err := os.Stat(got); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("DefaultPath created a file: %v", err)
	}
}

func TestLoadMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent", "config.json")
	got, err := Load(path, false)
	if err != nil || got != Defaults() {
		t.Fatalf("optional missing: got %+v, err %v", got, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Load created parent: %v", err)
	}
	if _, err := Load(path, true); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("required missing error = %v", err)
	}
}

func TestLoadDefaultsAndOverrides(t *testing.T) {
	for _, tc := range []struct {
		body string
		want Config
	}{
		{`{}`, Defaults()},
		{`{"server":"https://example.test","username":"alice","destination":"music","playlist_id":"42"}`, Config{Server: "https://example.test", Username: "alice", Destination: "music", Playlist: "DAP", PlaylistID: "42", FilenameFormat: "{song_name}"}},
		{`{"playlist":"","filename_format":""}`, Config{}},
	} {
		got, err := Load(writeConfig(t, tc.body), true)
		if err != nil || got != tc.want {
			t.Errorf("body %s: got %+v, err %v", tc.body, got, err)
		}
	}
}

func TestLoadRejectsInvalidJSONWithoutSecrets(t *testing.T) {
	const secret = "DO-NOT-DISCLOSE-password"
	bodies := []string{
		`{"password":"` + secret + `",`,
		`{"password":"` + secret + `","` + secret + `":1}`,
		`{"password":"` + secret + `"} {"server":"x"}`,
		`{"password":"` + secret + `"} ` + secret,
		`{"password":{"` + secret + `":1}}`,
		`{"password":"` + secret + `","server":17}`,
		``, `null`, `[]`,
	}
	for _, body := range bodies {
		_, err := Load(writeConfig(t, body), true)
		if err == nil {
			t.Errorf("accepted invalid JSON: %q", body)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error disclosed a secret: %s", err)
		}
	}
}

func TestInitAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "one", "two", "config.json")
	if err := Init(path); err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Server = "https://music.example.com"
	got, err := Load(path, true)
	if err != nil || got != want {
		t.Fatalf("initialized config = %+v, err %v", got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"password", "playlist_id"} {
		if _, ok := fields[key]; ok {
			t.Errorf("empty optional %q was written", key)
		}
	}
	if runtime.GOOS != "windows" {
		for _, item := range []struct {
			path string
			mode os.FileMode
		}{{path, 0600}, {filepath.Dir(path), 0700}, {filepath.Dir(filepath.Dir(path)), 0700}} {
			info, err := os.Stat(item.path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != item.mode {
				t.Errorf("%s mode %o, want %o", item.path, info.Mode().Perm(), item.mode)
			}
		}
	}
	if err := Init(path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second Init = %v, want exists", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(data) {
		t.Fatalf("Init changed existing file: %v", err)
	}
	full := Config{Server: "https://example.test", Username: "alice", Password: "test-only-secret", Destination: "music", Playlist: "test", PlaylistID: "123", FilenameFormat: "{song_name}"}
	encoded, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	got, err = Load(path, true)
	if err != nil || got != full {
		t.Fatalf("round trip failed: %v", err)
	}
}

func TestLoadPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits are not supported")
	}
	for _, mode := range []os.FileMode{0600, 0400, 0640, 0604, 0644} {
		path := writeConfig(t, `{"password":"DO-NOT-DISCLOSE-password"}`)
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		_, err := Load(path, true)
		if mode&0077 == 0 {
			if err != nil {
				t.Errorf("private mode %o: %v", mode, err)
			}
		} else if err == nil {
			t.Errorf("accepted insecure mode %o", mode)
		} else if strings.Contains(err.Error(), "DO-NOT-DISCLOSE-password") {
			t.Errorf("secret disclosed: %v", err)
		}
	}
}

func TestLoadDirectoryIsError(t *testing.T) {
	if _, err := Load(t.TempDir(), false); err == nil {
		t.Fatal("accepted directory")
	}
}
