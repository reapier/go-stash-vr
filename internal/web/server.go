package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/reapier/go-stash-vr/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

type Server struct {
	store     *store.Store
	apiKey    string
	apiURL    string
	session   *sessionManager
	templates map[string]*template.Template
	static    fs.FS
	now       func() time.Time
}

func NewServer(st *store.Store, apiKey, apiURL, sessionSecret string) *Server {
	s := &Server{
		store:     st,
		apiKey:    apiKey,
		apiURL:    apiURL,
		session:   newSessionManager(sessionSecret),
		templates: map[string]*template.Template{},
		now:       time.Now,
	}
	for _, page := range []string{"index", "scene", "config", "login", "error"} {
		t := template.New("base")
		t = template.Must(t.ParseFS(templateFS, "templates/base.html", "templates/"+page+".html"))
		s.templates[page] = t
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	s.static = sub
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(s.static))))
	mux.HandleFunc("GET /{$}", s.handleRoot)
	mux.HandleFunc("GET /filter/{name}", s.handleFilter)
	mux.HandleFunc("GET /scene/{id}", s.handleScene)
	mux.HandleFunc("GET /login", s.handleLoginGet)
	mux.HandleFunc("POST /login", s.handleLoginPost)
	mux.HandleFunc("GET /logout", s.handleLogout)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /config", s.handleConfigGet)
	mux.HandleFunc("POST /config", s.handleConfigPost)
	mux.HandleFunc("/deovr", s.handleDeoVRList)
	mux.HandleFunc("/deovr/{id}", s.handleDeoVRScene)
	mux.HandleFunc("GET /thumb/{id}", s.handleImageProxy)
	mux.HandleFunc("GET /image/{id}", s.handleImageProxy)
	mux.HandleFunc("GET /script_proxy/{id}", s.handleScriptProxy)
	mux.HandleFunc("GET /heatmap_proxy/{id}", s.handleHeatmapProxy)
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("/", s.handleNotFound)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) baseView(r *http.Request, title string, showNav bool, activeFilter string, view store.View) BaseView {
	b := BaseView{
		Title:        title,
		ShowNav:      showNav,
		AuthRequired: s.store.AuthRequired(),
	}
	if showNav {
		for _, f := range view.Filters {
			if !f.Enabled {
				continue
			}
			b.NavFilters = append(b.NavFilters, NavFilter{
				Name:   f.Name,
				URL:    "/filter/" + pathEscape(f.Name),
				Active: f.Name == activeFilter,
			})
		}
	}
	if view.LastError != "" {
		if view.RefreshedAt.IsZero() {
			b.Banner = "Stash is unreachable — retrying…"
		} else {
			b.Banner = "Stash unreachable — showing cached data from " + view.RefreshedAt.Local().Format("15:04")
		}
	}
	return b
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, page string, data any) {
	t, ok := s.templates[page]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base.html", data); err != nil {
		slog.Error("render template", "page", page, "err", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, status int, message string) {
	view := s.store.View()
	s.render(w, r, status, "error", ErrorView{
		BaseView: s.baseView(r, "Error", s.isLoggedIn(r), "", view),
		Code:     status,
		Message:  message,
	})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func (s *Server) handleNotFound(w http.ResponseWriter, r *http.Request) {
	s.renderError(w, r, http.StatusNotFound, "Page not found")
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}
