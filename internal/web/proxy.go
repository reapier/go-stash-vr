package web

import (
	"io"
	"log/slog"
	"net/http"
	"strings"
)

func redirectPlaceholder(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/static/placeholder.svg", http.StatusFound)
}

func (s *Server) handleImageProxy(w http.ResponseWriter, r *http.Request) {
	id, ok := parseSceneID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	view := s.store.View()
	sc := view.ScenesByID[id]
	if sc == nil || sc.Paths.Screenshot == "" {
		redirectPlaceholder(w, r)
		return
	}
	resp, err := s.store.Fetch(r.Context(), sc.Paths.Screenshot)
	if err != nil {
		slog.Warn("image proxy fetch failed", "scene", id, "err", err)
		redirectPlaceholder(w, r)
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(strings.ToLower(ct), "image/") {
		slog.Warn("image proxy miss", "scene", id, "status", resp.StatusCode, "content_type", ct)
		redirectPlaceholder(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Warn("image proxy copy failed", "scene", id, "err", err)
	}
}

func (s *Server) handleScriptProxy(w http.ResponseWriter, r *http.Request) {
	id, ok := parseSceneID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	view := s.store.View()
	sc := view.ScenesByID[id]
	if sc == nil || sc.Paths.Funscript == "" {
		http.NotFound(w, r)
		return
	}
	resp, err := s.store.Fetch(r.Context(), sc.Paths.Funscript)
	if err != nil {
		slog.Warn("script proxy fetch failed", "scene", id, "err", err)
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		slog.Warn("script proxy miss", "scene", id, "status", resp.StatusCode)
		http.NotFound(w, r)
		return
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Warn("script proxy copy failed", "scene", id, "err", err)
	}
}

func (s *Server) handleHeatmapProxy(w http.ResponseWriter, r *http.Request) {
	id, ok := parseSceneID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	view := s.store.View()
	sc := view.ScenesByID[id]
	if sc == nil || sc.Paths.InteractiveHeatmap == "" {
		redirectPlaceholder(w, r)
		return
	}
	resp, err := s.store.Fetch(r.Context(), sc.Paths.InteractiveHeatmap)
	if err != nil {
		slog.Warn("heatmap proxy fetch failed", "scene", id, "err", err)
		redirectPlaceholder(w, r)
		return
	}
	defer resp.Body.Close()
	ct := resp.Header.Get("Content-Type")
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(strings.ToLower(ct), "image/") {
		slog.Warn("heatmap proxy miss", "scene", id, "status", resp.StatusCode, "content_type", ct)
		redirectPlaceholder(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, resp.Body); err != nil {
		slog.Warn("heatmap proxy copy failed", "scene", id, "err", err)
	}
}
