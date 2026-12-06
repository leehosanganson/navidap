package syncer

import "strings"

type Collision struct {
	Path   string
	Tracks []Track
}

// Collisions uses the same generated filenames as sync planning.
func Collisions(tracks []Track, format string) ([]Collision, error) {
	groups := []Collision{}
	indices := map[string]int{}
	seen := map[string]bool{}
	for _, t := range tracks {
		path, err := formattedFilename(t, format)
		if err != nil {
			return nil, err
		}
		if seen[t.ID] {
			continue
		}
		seen[t.ID] = true
		folded := strings.ToLower(path)
		i, ok := indices[folded]
		if !ok {
			i = len(groups)
			indices[folded] = i
			groups = append(groups, Collision{Path: path})
		}
		groups[i].Tracks = append(groups[i].Tracks, t)
	}
	result := []Collision{}
	for _, g := range groups {
		if len(g.Tracks) > 1 {
			result = append(result, g)
		}
	}
	return result, nil
}
