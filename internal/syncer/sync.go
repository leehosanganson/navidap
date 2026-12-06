package syncer

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const manifestName = ".navidap.json"
const lockName = ".navidap.lock"

type Track struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Artist     string `json:"artist"`
	Album      string `json:"album"`
	Year       int    `json:"year,omitempty"`
	Track      int    `json:"track,omitempty"`
	DiscNumber int    `json:"discNumber,omitempty"`
	Suffix     string `json:"suffix"`
	Size       int64  `json:"size"`
}
type File struct {
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Title string `json:"title,omitempty"`
}
type manifest struct {
	Version int             `json:"version"`
	Source  string          `json:"source"`
	Files   map[string]File `json:"files"`
}
type Rename struct{ ID, From, To string }
type Plan struct {
	Add    []Track
	Remove []string
	Rename []Rename
	Paths  map[string]string
	Keep   int
}
type Options struct {
	Apply          bool
	AllowEmpty     bool
	FilenameFormat string
	// A nil selection applies every change. A non-nil selection applies only true keys.
	Selection    map[string]bool
	ExpectedPlan string
}

func (p Plan) Fingerprint() string {
	data, _ := json.Marshal(p)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
func AddKey(id string) string      { return "add:" + id }
func RemoveKey(path string) string { return "remove:" + path }
func RenameKey(id string) string   { return "rename:" + id }

type Downloader interface {
	Download(context.Context, string, io.Writer) error
}

func filename(t Track) (string, error) {
	if t.ID == "" || t.Size < 0 {
		return "", errors.New("invalid track ID or size")
	}
	suffix := strings.ToLower(t.Suffix)
	if len(suffix) == 0 || len(suffix) > 10 {
		return "", fmt.Errorf("invalid audio suffix for %q", t.ID)
	}
	for _, c := range suffix {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return "", fmt.Errorf("invalid audio suffix for %q", t.ID)
		}
	}
	sum := sha256.Sum256([]byte(t.ID))
	return hex.EncodeToString(sum[:]) + "." + suffix, nil
}

// Sync owns only manifest-listed files. An os.Root confines all card operations.
func Sync(ctx context.Context, dir, source string, tracks []Track, downloader Downloader, opts Options) (Plan, error) {
	plan := Plan{Paths: map[string]string{}}
	if opts.FilenameFormat != "" {
		if err := ValidateFormat(opts.FilenameFormat); err != nil {
			return plan, err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return plan, fmt.Errorf("destination must already exist: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return plan, errors.New("destination must be a real directory, not a symlink")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return plan, err
	}
	defer root.Close()
	if opts.Apply {
		if err = root.Mkdir(lockName, 0700); err != nil {
			return plan, errors.New("cannot acquire destination lock; another sync may be running (see README for stale locks)")
		}
		defer root.Remove(lockName)
	} else if _, err = root.Lstat(lockName); !errors.Is(err, os.ErrNotExist) {
		return plan, errors.New("destination is locked")
	}
	m := manifest{Version: 1, Source: source, Files: map[string]File{}}
	if info, err = root.Lstat(manifestName); err == nil {
		if !info.Mode().IsRegular() {
			return plan, errors.New("manifest must be a regular file")
		}
		f, e := root.Open(manifestName)
		if e != nil {
			return plan, e
		}
		dec := json.NewDecoder(io.LimitReader(f, 16<<20))
		m = manifest{}
		e = dec.Decode(&m)
		if e == nil {
			var extra any
			if dec.Decode(&extra) != io.EOF {
				e = errors.New("trailing manifest data")
			}
		}
		f.Close()
		if e != nil {
			return plan, fmt.Errorf("read manifest: %w", e)
		}
		if (m.Version != 1 && m.Version != 2) || m.Source == "" || m.Source != source || m.Files == nil {
			return plan, errors.New("manifest version or source mismatch; use a separate destination for this server, account, and playlist")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return plan, err
	}
	paths := map[string]bool{}
	for id, file := range m.Files {
		if id == "" || file.Path == "" || filepath.Base(file.Path) != file.Path || strings.ContainsAny(file.Path, "/\\:") || strings.HasPrefix(file.Path, ".") || file.Size < 0 || paths[strings.ToLower(file.Path)] {
			return plan, errors.New("invalid or duplicate path in manifest")
		}
		paths[strings.ToLower(file.Path)] = true
		expected, e := filename(Track{ID: id, Suffix: strings.TrimPrefix(filepath.Ext(file.Path), "."), Size: file.Size})
		if e != nil || (m.Version == 1 && expected != file.Path) {
			return plan, errors.New("manifest path does not match track ID")
		}
		if stat, e := root.Lstat(file.Path); e == nil {
			if !stat.Mode().IsRegular() {
				return plan, fmt.Errorf("managed file is not regular: %s", file.Path)
			}
		} else if !errors.Is(e, os.ErrNotExist) {
			return plan, e
		}
	}
	directory, e := root.Open(".")
	if e != nil {
		return plan, e
	}
	entries, e := directory.ReadDir(-1)
	directory.Close()
	if e != nil {
		return plan, e
	}
	desired := map[string]Track{}
	wantedPaths := map[string]string{}
	for _, t := range tracks {
		path, e := formattedFilename(t, opts.FilenameFormat)
		if e != nil {
			return plan, e
		}
		if prev, ok := desired[t.ID]; ok {
			if prev.Suffix != t.Suffix || prev.Size != t.Size {
				return plan, errors.New("conflicting duplicate track")
			}
			continue
		}
		desired[t.ID] = t
		folded := strings.ToLower(path)
		if other, ok := wantedPaths[folded]; ok && other != t.ID {
			return plan, fmt.Errorf("filename collision for %q; add {artist}, {album}, or {id} to filename_format", path)
		}
		wantedPaths[folded] = t.ID
		plan.Paths[t.ID] = path
		for owner, file := range m.Files {
			if owner != t.ID && strings.EqualFold(file.Path, path) {
				return plan, fmt.Errorf("filename is reserved by another managed song: %s", path)
			}
		}
		old, owned := m.Files[t.ID]
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), path) && (!owned || entry.Name() != old.Path) {
				return plan, fmt.Errorf("filename conflicts with existing directory entry: %s", path)
			}
		}
		if owned && !strings.EqualFold(filepath.Ext(old.Path), filepath.Ext(path)) {
			return plan, fmt.Errorf("audio format changed for %q; use a new destination", t.ID)
		}
		if owned && old.Path != path {
			if !strings.EqualFold(old.Path, path) {
				if _, e := root.Lstat(path); e == nil {
					return plan, fmt.Errorf("rename destination already exists: %s", path)
				} else if !errors.Is(e, os.ErrNotExist) {
					return plan, e
				}
			} else {
				return plan, fmt.Errorf("case-only rename requires an intermediate filename: %s", path)
			}
			plan.Rename = append(plan.Rename, Rename{ID: t.ID, From: old.Path, To: path})
			path = old.Path
		}
		stat, e := root.Lstat(path)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			return plan, e
		}
		if e == nil && (!owned || old.Path != path) {
			return plan, fmt.Errorf("refusing to overwrite untracked file %s", path)
		}
		if e == nil && stat.Mode().IsRegular() && stat.Size() == old.Size && (t.Size == 0 || t.Size == old.Size) {
			plan.Keep++
			continue
		}
		plan.Add = append(plan.Add, t)
	}
	for id, file := range m.Files {
		if _, ok := desired[id]; !ok {
			plan.Remove = append(plan.Remove, file.Path)
		}
	}
	sort.Slice(plan.Add, func(i, j int) bool { return plan.Add[i].ID < plan.Add[j].ID })
	sort.Strings(plan.Remove)
	sort.Slice(plan.Rename, func(i, j int) bool { return plan.Rename[i].ID < plan.Rename[j].ID })
	if len(desired) == 0 && len(m.Files) > 0 && !opts.AllowEmpty {
		return plan, errors.New("playlist is empty; use --allow-empty only if you intend to remove all managed songs")
	}
	if opts.ExpectedPlan != "" && plan.Fingerprint() != opts.ExpectedPlan {
		return plan, errors.New("sync plan changed since confirmation; preview again")
	}
	if opts.Selection != nil {
		adds := []Track{}
		for _, t := range plan.Add {
			if opts.Selection[AddKey(t.ID)] {
				adds = append(adds, t)
			}
		}
		plan.Add = adds
		removes := []string{}
		for _, p := range plan.Remove {
			if opts.Selection[RemoveKey(p)] {
				removes = append(removes, p)
			}
		}
		plan.Remove = removes
		renames := []Rename{}
		for _, r := range plan.Rename {
			if opts.Selection[RenameKey(r.ID)] {
				renames = append(renames, r)
			}
		}
		plan.Rename = renames
	}
	if !opts.Apply {
		return plan, nil
	}
	for _, t := range plan.Add {
		if err = ctx.Err(); err != nil {
			return plan, err
		}
		path := plan.Paths[t.ID]
		if old, ok := m.Files[t.ID]; ok {
			path = old.Path
		}
		var size int64
		err = atomicWrite(root, path, func(w io.Writer) error {
			counter := &countWriter{w: w}
			e := downloader.Download(ctx, t.ID, counter)
			size = counter.n
			if e == nil && (size == 0 || t.Size > 0 && size != t.Size) {
				e = fmt.Errorf("download size mismatch for %q: got %d, expected %d", t.ID, size, t.Size)
			}
			return e
		})
		if err != nil {
			return plan, err
		}
		m.Files[t.ID] = File{Path: path, Size: size, Title: t.Title}
		// Checkpoint each completed song so an interrupted large sync can resume.
		if err = save(root, m); err != nil {
			return plan, err
		}
	}
	for _, r := range plan.Rename {
		if err = ctx.Err(); err != nil {
			return plan, err
		}
		old, ok := m.Files[r.ID]
		if !ok {
			continue
		}
		if _, err = root.Lstat(old.Path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return plan, err
		}
		if _, err = root.Lstat(r.To); err == nil {
			return plan, fmt.Errorf("rename destination already exists: %s", r.To)
		} else if !errors.Is(err, os.ErrNotExist) {
			return plan, err
		}
		if err = root.Rename(old.Path, r.To); err != nil {
			return plan, err
		}
		old.Path = r.To
		m.Files[r.ID] = old
		if err = save(root, m); err != nil {
			return plan, err
		}
	}
	for _, path := range plan.Remove {
		if err = ctx.Err(); err != nil {
			return plan, err
		}
		if err = root.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return plan, err
		}
		for id, f := range m.Files {
			if f.Path == path {
				delete(m.Files, id)
				break
			}
		}
		if err = save(root, m); err != nil {
			return plan, err
		}
	}
	return plan, save(root, m)
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, e := c.w.Write(p)
	c.n += int64(n)
	return n, e
}
func save(root *os.Root, m manifest) error {
	m.Version = 2
	return atomicWrite(root, manifestName, func(w io.Writer) error { return json.NewEncoder(w).Encode(m) })
}
func atomicWrite(root *os.Root, path string, write func(io.Writer) error) error {
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	temp := ".navidap-" + hex.EncodeToString(nonce[:]) + ".tmp"
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	err = write(f)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temp, path)
}
