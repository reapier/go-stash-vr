package stash

import "testing"

func TestDeriveSceneTypeTagOverrides(t *testing.T) {
	s := &Scene{
		Files: []File{{Basename: "movie_MKX200.mp4"}},
		Tags:  []Tag{{Name: "DOME"}, {Name: "TB"}},
	}
	DeriveSceneType(s)
	if !s.Is3D || s.ScreenType != "dome" || s.StereoMode != "tb" {
		t.Fatalf("got is3d=%v screen=%q stereo=%q", s.Is3D, s.ScreenType, s.StereoMode)
	}

	s = &Scene{
		Files: []File{{Basename: "movie_MKX200.mp4"}},
		Tags:  []Tag{{Name: "FLAT"}, {Name: "SBS"}, {Name: "MONO"}},
	}
	DeriveSceneType(s)
	if s.Is3D || s.ScreenType != "flat" || s.StereoMode != "" {
		t.Fatalf("FLAT/MONO: got is3d=%v screen=%q stereo=%q", s.Is3D, s.ScreenType, s.StereoMode)
	}
}

func TestPrepareSceneSetsProxyPaths(t *testing.T) {
	s := &Scene{ID: "42", Files: []File{{Basename: "a.mp4"}}}
	PrepareScene(s, "key")
	if s.Thumb != "/thumb/42" || s.Image != "/image/42" || s.Heatmap != "/heatmap_proxy/42" {
		t.Fatalf("unexpected derived paths: %+v", s)
	}
	if s.File.Basename != "a.mp4" {
		t.Fatalf("file shortcut not set")
	}
}
