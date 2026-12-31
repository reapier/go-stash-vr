package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/reapier/go-stash-vr/internal/stash"
	"github.com/reapier/go-stash-vr/internal/store"
)

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if !s.isLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	view := s.store.View()
	for _, f := range view.Filters {
		if f.Enabled {
			http.Redirect(w, r, "/filter/"+pathEscape(f.Name), http.StatusFound)
			return
		}
	}
	s.render(w, r, http.StatusOK, "index", IndexView{
		BaseView:     s.baseView(r, "go-stash-vr", true, "", view),
		EmptyMessage: "No enabled filters. Open Config to enable one.",
	})
}

func (s *Server) handleFilter(w http.ResponseWriter, r *http.Request) {
	if !s.isLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	name := r.PathValue("name")
	view := s.store.View()
	f, ok := store.FindFilter(view.Filters, name)
	if !ok {
		s.renderError(w, r, http.StatusNotFound, "Filter not found")
		return
	}
	scenes := store.SelectScenes(view, f)
	iv := IndexView{
		BaseView:      s.baseView(r, f.Name, true, f.Name, view),
		CurrentFilter: f.Name,
		SceneCount:    len(scenes),
		Scenes:        buildSceneCards(scenes, view.Config.TitleAsFilename),
	}
	if len(scenes) == 0 {
		if view.RefreshedAt.IsZero() {
			iv.EmptyMessage = "No scenes loaded yet — waiting for Stash."
		} else {
			iv.EmptyMessage = "No scenes match this filter."
		}
	}
	s.render(w, r, http.StatusOK, "index", iv)
}

func buildSceneCards(scenes []*stash.Scene, titleAsFilename bool) []SceneCardView {
	cards := make([]SceneCardView, 0, len(scenes))
	for _, sc := range scenes {
		names := make([]string, 0, len(sc.Performers))
		for _, p := range sc.Performers {
			names = append(names, p.Name)
		}
		card := SceneCardView{
			ID:            sc.ID,
			Title:         sc.TitleOrFilename(titleAsFilename),
			ThumbURL:      "/thumb/" + sc.ID,
			DurationLabel: fmtDuration(int(sc.File.Duration)),
			TypeLabel:     "2D",
			PerformerText: strings.Join(names, ", "),
			Interactive:   sc.Interactive,
		}
		if sc.Is3D {
			card.TypeLabel = "VR"
			card.ProjectionLabel = screenLabel(sc.ScreenType)
		}
		if sc.Interactive {
			card.HeatmapURL = "/heatmap_proxy/" + sc.ID
		}
		cards = append(cards, card)
	}
	return cards
}

func (s *Server) handleScene(w http.ResponseWriter, r *http.Request) {
	if !s.isLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	id := r.PathValue("id")
	view := s.store.View()
	sc := view.ScenesByID[id]
	if sc == nil {
		s.renderError(w, r, http.StatusNotFound, "Scene not found")
		return
	}
	s.render(w, r, http.StatusOK, "scene", DetailView{
		BaseView: s.baseView(r, sc.TitleOrFilename(view.Config.TitleAsFilename), true, "", view),
		Scene:    s.buildSceneDetail(sc, view),
	})
}

func (s *Server) buildSceneDetail(sc *stash.Scene, view store.View) SceneDetailView {
	base := stashWebBase(s.apiURL)
	v := SceneDetailView{
		ID:              sc.ID,
		Title:           sc.TitleOrFilename(view.Config.TitleAsFilename),
		Description:     sc.Details,
		ImageURL:        "/image/" + sc.ID,
		HeatmapURL:      "/heatmap_proxy/" + sc.ID,
		Is3D:            sc.Is3D,
		Interactive:     sc.Interactive,
		TypeLabel:       "2D",
		ProjectionLabel: screenLabel(sc.ScreenType),
		StereoLabel:     strings.ToUpper(sc.StereoMode),
		DurationLabel:   fmtDuration(int(sc.File.Duration)),
		ResolutionLabel: resolutionLabel(sc.File),
		SizeLabel:       humanSize(sc.File.Size),
		RatingLabel:     ratingLabel(sc.Rating100),
	}
	if sc.Is3D {
		v.TypeLabel = "VR"
	} else {
		v.ProjectionLabel = ""
	}
	for _, p := range sc.Performers {
		v.Performers = append(v.Performers, LinkView{
			Name: p.Name,
			URL:  base + "/performers/" + url.PathEscape(p.ID),
		})
	}
	if sc.Studio != nil {
		v.Studio = &LinkView{
			Name: sc.Studio.Name,
			URL:  base + "/studios/" + url.PathEscape(sc.Studio.ID),
		}
	}
	for _, t := range sc.Tags {
		v.Tags = append(v.Tags, LinkView{
			Name: t.Name,
			URL:  base + "/tags/" + url.PathEscape(t.ID),
		})
	}
	for _, m := range sc.SceneMarkers {
		v.Markers = append(v.Markers, MarkerView{
			Title:     m.Title,
			TimeLabel: fmtDuration(int(m.Seconds)),
		})
	}
	return v
}

func resolutionLabel(f stash.File) string {
	switch {
	case f.Width > 0 && f.Height > 0:
		return fmt.Sprintf("%d×%d", f.Width, f.Height)
	case f.Height > 0:
		return fmt.Sprintf("%dp", f.Height)
	default:
		return ""
	}
}

func ratingLabel(rating100 int) string {
	if rating100 <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f ★", float64(rating100)/20)
}

func (s *Server) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	if !s.store.AuthRequired() || s.isLoggedIn(r) {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	view := s.store.View()
	s.render(w, r, http.StatusOK, "login", LoginView{
		BaseView: s.baseView(r, "Login", false, "", view),
	})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	if !s.store.AuthRequired() {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	parseForm(r)
	username := r.PostFormValue("username")
	password := r.PostFormValue("password")
	if s.store.CheckCredentials(username, password) {
		s.setSessionCookie(w, r, s.store.Username())
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	view := s.store.View()
	s.render(w, r, http.StatusOK, "login", LoginView{
		BaseView: s.baseView(r, "Login", false, "", view),
		Error:    "Invalid username or password",
		Username: username,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.clearSessionCookie(w, r)
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (s *Server) buildConfigView(r *http.Request, view store.View, saved bool, errMsg string) ConfigView {
	cv := ConfigView{
		BaseView:        s.baseView(r, "Config", true, "", view),
		TitleAsFilename: view.Config.TitleAsFilename,
		Saved:           saved,
		Error:           errMsg,
	}
	for i, f := range view.Filters {
		toggle := "Enable"
		if f.Enabled {
			toggle = "Disable"
		}
		typeLabel := f.Type
		if typeLabel == "" {
			typeLabel = "CUSTOM"
		}
		cv.Filters = append(cv.Filters, ConfigFilterView{
			Name:        f.Name,
			Type:        f.Type,
			TypeLabel:   typeLabel,
			Enabled:     f.Enabled,
			CanUp:       i > 0,
			CanDown:     i < len(view.Filters)-1,
			ToggleLabel: toggle,
		})
	}
	return cv
}

func (s *Server) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	if !s.isLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	view := s.store.View()
	saved := r.URL.Query().Get("saved") == "1"
	s.render(w, r, http.StatusOK, "config", s.buildConfigView(r, view, saved, ""))
}

func (s *Server) handleConfigPost(w http.ResponseWriter, r *http.Request) {
	if !s.isLoggedIn(r) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	parseForm(r)
	action := r.PostFormValue("action")
	filterName := r.PostFormValue("filter")
	titleValue := strings.ToLower(strings.TrimSpace(r.PostFormValue("title_as_filename")))

	err := s.store.UpdateConfig(r.Context(), func(cfg *store.Config) error {
		switch action {
		case "toggle":
			i := filterIndex(cfg.Filters, filterName)
			if i < 0 {
				return errors.New("filter not found")
			}
			cfg.Filters[i].Enabled = !cfg.Filters[i].Enabled
		case "up":
			i := filterIndex(cfg.Filters, filterName)
			if i < 0 {
				return errors.New("filter not found")
			}
			if i == 0 {
				return errors.New("filter is already first")
			}
			cfg.Filters[i-1], cfg.Filters[i] = cfg.Filters[i], cfg.Filters[i-1]
		case "down":
			i := filterIndex(cfg.Filters, filterName)
			if i < 0 {
				return errors.New("filter not found")
			}
			if i >= len(cfg.Filters)-1 {
				return errors.New("filter is already last")
			}
			cfg.Filters[i], cfg.Filters[i+1] = cfg.Filters[i+1], cfg.Filters[i]
		case "title_as_filename":
			cfg.TitleAsFilename = titleValue == "true" || titleValue == "1" || titleValue == "on" || titleValue == "yes"
		default:
			return errors.New("unknown action")
		}
		return nil
	})
	if err != nil {
		view := s.store.View()
		s.render(w, r, http.StatusInternalServerError, "config", s.buildConfigView(r, view, false, err.Error()))
		return
	}
	http.Redirect(w, r, "/config?saved=1", http.StatusSeeOther)
}

func filterIndex(filters []store.Filter, name string) int {
	for i, f := range filters {
		if f.Name == name {
			return i
		}
	}
	return -1
}
