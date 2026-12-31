package store

import (
	"math/rand"
	"sort"
	"strings"

	"github.com/reapier/go-stash-vr/internal/stash"
)

// SelectScenes applies a filter's filter_name and sort_name to a snapshot.
func SelectScenes(view View, filter Filter) []*stash.Scene {
	var selected []*stash.Scene
	switch filter.FilterName {
	case "", "default":
		selected = append(selected, view.Scenes...)
	case "tag":
		for _, s := range view.Scenes {
			for _, t := range s.Tags {
				if t.ID == filter.ID {
					selected = append(selected, s)
					break
				}
			}
		}
	case "2d":
		for _, s := range view.Scenes {
			if !s.Is3D {
				selected = append(selected, s)
			}
		}
	case "3d":
		for _, s := range view.Scenes {
			if s.Is3D {
				selected = append(selected, s)
			}
		}
	case "star":
		for _, s := range view.Scenes {
			if s.Rating100 == 100 {
				selected = append(selected, s)
			}
		}
	case "interactive":
		for _, s := range view.Scenes {
			if s.Interactive {
				selected = append(selected, s)
			}
		}
	case "markers":
		for _, s := range view.Scenes {
			if len(s.SceneMarkers) > 0 {
				selected = append(selected, s)
			}
		}
	case "studio":
		for _, s := range view.Scenes {
			if s.Studio != nil && s.Studio.ID == filter.StudioID {
				selected = append(selected, s)
			}
		}
	case "sub-studio":
		allowed := map[string]bool{filter.StudioID: true}
		for _, st := range view.Studios {
			if st.ID == filter.StudioID {
				for _, child := range st.ChildStudios {
					allowed[child.ID] = true
				}
				break
			}
		}
		for _, s := range view.Scenes {
			if s.Studio != nil && allowed[s.Studio.ID] {
				selected = append(selected, s)
			}
		}
	case "performer":
		for _, s := range view.Scenes {
			for _, p := range s.Performers {
				if p.ID == filter.PerformerID {
					selected = append(selected, s)
					break
				}
			}
		}
	case "random":
		if len(view.Scenes) > 30 {
			perm := rand.Perm(len(view.Scenes))
			for _, i := range perm[:30] {
				selected = append(selected, view.Scenes[i])
			}
		} else {
			selected = append(selected, view.Scenes...)
		}
	default:
		selected = append(selected, view.Scenes...)
	}
	return sortScenes(selected, filter.SortName)
}

func sortScenes(scenes []*stash.Scene, sortName string) []*stash.Scene {
	switch sortName {
	case "date":
		sort.SliceStable(scenes, func(i, j int) bool {
			a, b := scenes[i].Date, scenes[j].Date
			if a == "" {
				return false
			}
			if b == "" {
				return true
			}
			return a > b
		})
	case "date_asc":
		sort.SliceStable(scenes, func(i, j int) bool {
			return scenes[i].Date < scenes[j].Date
		})
	case "updated_at":
		sort.SliceStable(scenes, func(i, j int) bool {
			a, b := scenes[i].UpdatedAt, scenes[j].UpdatedAt
			if a == "" {
				return false
			}
			if b == "" {
				return true
			}
			return a > b
		})
	case "created_at":
		sort.SliceStable(scenes, func(i, j int) bool {
			a, b := scenes[i].CreatedAt, scenes[j].CreatedAt
			if a == "" {
				return false
			}
			if b == "" {
				return true
			}
			return a > b
		})
	case "title":
		// Deliberate fix over the Python app, which sorted titles reverse
		// alphabetically by accident.
		sort.SliceStable(scenes, func(i, j int) bool {
			a, b := strings.ToLower(scenes[i].Title), strings.ToLower(scenes[j].Title)
			if a == b {
				return scenes[i].Title < scenes[j].Title
			}
			return a < b
		})
	case "random":
		rand.Shuffle(len(scenes), func(i, j int) {
			scenes[i], scenes[j] = scenes[j], scenes[i]
		})
	case "play_count":
		sort.SliceStable(scenes, func(i, j int) bool {
			return scenes[i].PlayCount > scenes[j].PlayCount
		})
	case "interactive_speed":
		speed := func(s *stash.Scene) int {
			if s.InteractiveSpeed == nil {
				return 0
			}
			return *s.InteractiveSpeed
		}
		sort.SliceStable(scenes, func(i, j int) bool {
			return speed(scenes[i]) < speed(scenes[j])
		})
	}
	return scenes
}
