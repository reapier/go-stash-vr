package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/reapier/go-stash-vr/internal/stash"
	"github.com/reapier/go-stash-vr/internal/store"
)

func (s *Server) handleDeoVRList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parseForm(r)

	authorized := "0"
	if !s.isLoggedIn(r) {
		if hasLoginForm(r) && s.store.CheckCredentials(formUsername(r), formPassword(r)) {
			authorized = "1"
		} else {
			writeDeoVRLoginRequired(w)
			return
		}
	}

	view := s.store.View()
	root := externalRoot(r)
	rootNoSlash := strings.TrimSuffix(root, "/")
	groups := make([]any, 0, len(view.Filters))
	for _, f := range view.Filters {
		if !f.Enabled {
			continue
		}
		scenes := store.SelectScenes(view, f)
		list := make([]any, 0, len(scenes))
		for _, sc := range scenes {
			list = append(list, map[string]any{
				"title":        sc.TitleOrFilename(view.Config.TitleAsFilename),
				"videoLength":  int(sc.File.Duration),
				"thumbnailUrl": rootNoSlash + sc.Thumb,
				"video_url":    root + "deovr/" + sc.ID,
			})
		}
		groups = append(groups, map[string]any{"name": f.Name, "list": list})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authorized": authorized,
		"scenes":     groups,
	})
}

func writeDeoVRLoginRequired(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authorized": "0",
		"scenes": []any{
			map[string]any{"name": "Login required", "list": []any{}},
		},
	})
}

func (s *Server) handleDeoVRScene(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id, ok := parseSceneID(r.PathValue("id"))
	if !ok {
		writeJSONError(w, http.StatusNotFound, "scene not found")
		return
	}
	parseForm(r)

	if !s.isLoggedIn(r) {
		if hasLoginForm(r) && s.store.CheckCredentials(formUsername(r), formPassword(r)) {
			if user := s.store.Username(); user != "" {
				s.setSessionCookie(w, r, user)
			}
		} else {
			writeDeoVRLoginRequired(w)
			return
		}
	}

	sc, err := s.store.FindSceneFresh(r.Context(), id)
	if err != nil {
		if errors.Is(err, stash.ErrNotFound) {
			writeJSONError(w, http.StatusNotFound, "scene not found")
		} else {
			writeJSONError(w, http.StatusBadGateway, "stash unavailable")
		}
		return
	}
	view := s.store.View()
	writeJSON(w, http.StatusOK, s.buildDeoVRScene(sc, view, externalRoot(r)))
}

func parseSceneID(raw string) (string, bool) {
	raw = strings.TrimSuffix(raw, ".json")
	if raw == "" {
		return "", false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return raw, true
}

func (s *Server) buildDeoVRScene(sc *stash.Scene, view store.View, root string) map[string]any {
	rootNoSlash := strings.TrimSuffix(root, "/")
	data := map[string]any{
		"id":             sc.ID,
		"title":          sc.TitleOrFilename(view.Config.TitleAsFilename),
		"authorized":     1,
		"description":    sc.Details,
		"thumbnailUrl":   rootNoSlash + sc.Thumb,
		"isFavorite":     false,
		"isWatchlist":    false,
		"fullVideoReady": true,
		"fullAccess":     true,
		"videoLength":    int(sc.File.Duration),
	}
	if s.apiKey != "" {
		data["videoPreview"] = appendQueryParam(sc.Paths.Preview, "apikey="+s.apiKey)
	} else {
		data["videoPreview"] = sc.Paths.Preview
	}
	vs := map[string]any{
		"resolution": sc.File.Height,
		"height":     sc.File.Height,
		"width":      sc.File.Width,
		"size":       sc.File.Size,
		"url":        sc.Paths.Stream,
	}
	data["encodings"] = []any{
		map[string]any{"name": "stream", "videoSources": []any{vs}},
	}
	data["is3d"] = sc.Is3D
	data["screenType"] = sc.ScreenType
	if sc.StereoMode != "" {
		data["stereoMode"] = sc.StereoMode
	}
	stamps := make([]any, 0, len(sc.SceneMarkers))
	for _, m := range sc.SceneMarkers {
		stamps = append(stamps, map[string]any{"ts": m.Seconds, "name": m.Title})
	}
	data["timeStamps"] = stamps
	actors := make([]any, 0, len(sc.Performers))
	for _, p := range sc.Performers {
		actors = append(actors, map[string]any{"id": p.ID, "name": p.Name})
	}
	data["actors"] = actors
	if sc.Interactive {
		data["isScripted"] = true
		scriptURL := sc.Paths.Funscript
		if s.apiKey != "" {
			scriptURL = root + "script_proxy/" + sc.ID
		}
		data["fleshlight"] = []any{
			map[string]any{
				"title": basenameStem(sc.File.Basename) + ".funscript",
				"url":   scriptURL,
			},
		}
	} else {
		data["isScripted"] = false
	}
	return data
}
