package syncer

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func ValidateFormat(format string) error {
	if strings.TrimSpace(format) == "" {
		return fmt.Errorf("filename format must not be empty")
	}
	rest := strings.NewReplacer("{song_name}", "", "{artist}", "", "{album}", "", "{id}", "").Replace(format)
	if strings.ContainsAny(rest, "{}") {
		return fmt.Errorf("unknown filename placeholder; use {song_name}, {artist}, {album}, or {id}")
	}
	if strings.ContainsAny(format, "/\\") {
		return fmt.Errorf("filename format cannot contain directories")
	}
	return nil
}
func formattedFilename(t Track, format string) (string, error) {
	if format == "" {
		return filename(t)
	}
	if _, err := filename(t); err != nil {
		return "", err
	}
	if err := ValidateFormat(format); err != nil {
		return "", err
	}
	title := t.Title
	if strings.TrimSpace(title) == "" {
		title = t.ID
	}
	name := strings.NewReplacer("{song_name}", title, "{artist}", t.Artist, "{album}", t.Album, "{id}", t.ID).Replace(format)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return "", fmt.Errorf("filename format produces an empty name for track %q", t.ID)
	}
	if len(name) > 180 {
		name = name[:180]
		for !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
		name = strings.TrimRight(name, " .")
	}
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9') {
		name = "_" + name
	}
	return name + "." + strings.ToLower(t.Suffix), nil
}
