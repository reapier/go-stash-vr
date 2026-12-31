package store

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/reapier/go-stash-vr/internal/stash"
)

type fakeStash struct {
	tags        []stash.Tag
	studios     []stash.Studio
	performers  []stash.Performer
	scenes      []stash.Scene
	authUser    string
	authHash    string
	createTags  []string
	createCalls int
	updateCalls int
	updateErr   error
	createErr   error
	lastDetails string
}

func (f *fakeStash) AllTags(context.Context) ([]stash.Tag, error) {
	return append([]stash.Tag(nil), f.tags...), nil
}
func (f *fakeStash) CreateTag(_ context.Context, name string) (*stash.Tag, error) {
	f.createTags = append(f.createTags, name)
	t := stash.Tag{ID: "new-" + name, Name: name}
	f.tags = append(f.tags, t)
	return &t, nil
}
func (f *fakeStash) AllStudios(context.Context) ([]stash.Studio, error) {
	return append([]stash.Studio(nil), f.studios...), nil
}
func (f *fakeStash) AllPerformers(context.Context) ([]stash.Performer, error) {
	return append([]stash.Performer(nil), f.performers...), nil
}
func (f *fakeStash) ScenesWithTag(_ context.Context, _ string, page, perPage int) ([]stash.Scene, int, error) {
	start := (page - 1) * perPage
	if start >= len(f.scenes) {
		return nil, len(f.scenes), nil
	}
	end := start + perPage
	if end > len(f.scenes) {
		end = len(f.scenes)
	}
	return append([]stash.Scene(nil), f.scenes[start:end]...), len(f.scenes), nil
}
func (f *fakeStash) Scene(_ context.Context, id string) (*stash.Scene, error) {
	for _, s := range f.scenes {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, stash.ErrNotFound
}
func (f *fakeStash) GeneralAuth(context.Context) (string, string, error) {
	return f.authUser, f.authHash, nil
}
func (f *fakeStash) CreateStudio(_ context.Context, name, details string) (*stash.Studio, error) {
	if f.createErr != nil {
		return nil, f.createErr
	}
	f.createCalls++
	f.lastDetails = details
	st := stash.Studio{ID: "99", Name: name, Details: details}
	f.studios = append(f.studios, st)
	return &st, nil
}
func (f *fakeStash) UpdateStudio(_ context.Context, id, name, details string) (*stash.Studio, error) {
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	f.updateCalls++
	f.lastDetails = details
	for i := range f.studios {
		if f.studios[i].ID == id {
			f.studios[i].Name = name
			f.studios[i].Details = details
			st := f.studios[i]
			return &st, nil
		}
	}
	st := stash.Studio{ID: id, Name: name, Details: details}
	f.studios = append(f.studios, st)
	return &st, nil
}
func (f *fakeStash) Fetch(context.Context, string) (*http.Response, error) {
	return nil, errors.New("not implemented")
}

func baseTags() []stash.Tag {
	tags := []stash.Tag{
		{ID: "1", Name: "export_deovr", Children: []stash.Tag{{ID: "10", Name: "4k"}}},
	}
	for _, n := range []string{"VR", "SBS", "TB", "FLAT", "DOME", "SPHERE", "FISHEYE", "MKX200", "Favorite", "MONO", "MKX220", "VRCA220"} {
		tags = append(tags, stash.Tag{ID: "tag-" + n, Name: n})
	}
	return tags
}

func sampleScene(id, title, date string) stash.Scene {
	return stash.Scene{
		ID: id, Title: title, Date: date, Rating100: 100,
		Files: []stash.File{{Basename: title + ".mp4", Width: 1920, Height: 1080, Size: 1024, Duration: 120}},
		Paths: stash.Paths{Screenshot: "https://stash.example/scene/" + id + "/screenshot", Stream: "https://stash.example/scene/" + id + "/stream"},
		Tags:  []stash.Tag{{ID: "1", Name: "export_deovr"}},
	}
}

func TestRefreshBuildsSnapshotAndFilters(t *testing.T) {
	cfgJSON := `{"config_studio":84,"filters":[{"name":"VR","type":"BUILTIN","filter_name":"3d","sort_name":"updated_at","enabled":true},{"name":"My Studio","type":"STUDIO","filter_name":"studio","sort_name":"date","enabled":true,"studio_id":"5"}],"title_as_filename":true,"custom_key":"keep-me"}`
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeStash{
		tags:       baseTags(),
		studios:    []stash.Studio{{ID: "5", Name: "My Studio", Details: "EXPORT_DEOVR"}, {ID: "9", Name: "Other", Details: ""}, {ID: "7", Name: ConfigStudioName, Details: cfgJSON}},
		performers: []stash.Performer{{ID: "3", Name: "Alice", Tags: []stash.Tag{{ID: "1", Name: "export_deovr"}}}},
		scenes:     []stash.Scene{sampleScene("11", "Scene A", "2026-01-02"), sampleScene("12", "Scene B", "2026-01-01")},
		authUser:   "user", authHash: string(hash),
	}
	st := New(f, "key", time.Minute)
	if err := st.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	v := st.View()
	if len(v.Scenes) != 2 || v.ScenesByID["11"] == nil {
		t.Fatalf("scenes not loaded: %+v", v.Scenes)
	}
	if v.ScenesByID["11"].Thumb != "/thumb/11" || v.ScenesByID["11"].Heatmap != "/heatmap_proxy/11" {
		t.Fatalf("scene not prepared: %+v", v.ScenesByID["11"])
	}
	if !v.Config.TitleAsFilename || string(v.Config.Extra["custom_key"]) != `"keep-me"` {
		t.Fatalf("config extra/title not preserved: %+v", v.Config)
	}
	names := make([]string, 0, len(v.Filters))
	for _, flt := range v.Filters {
		names = append(names, flt.Name)
	}
	joined := strings.Join(names, ",")
	for _, want := range []string{"VR", "Recent", "2D", "5star", "Random", "Interactive", "Markers", "My Studio", "Alice", "4k"} {
		if !strings.Contains(joined, want) {
			t.Errorf("filters %q missing %q", joined, want)
		}
	}
	if v.FavoriteTag == nil || v.FavoriteTag.Name != "Favorite" {
		t.Fatalf("favorite tag not found")
	}
	if !st.CheckCredentials("user", "pw") {
		t.Fatal("credentials should compare equal in fake")
	}
}

func TestFilterSemanticsAndTitleSort(t *testing.T) {
	scenes := []*stash.Scene{
		{ID: "1", Title: "bravo", Date: "2026-01-01", Rating100: 100, Is3D: true, Interactive: true, Studio: &stash.StudioRef{ID: "s1"}, Performers: []stash.PerformerRef{{ID: "p1"}}, Tags: []stash.Tag{{ID: "t1"}}, SceneMarkers: []stash.Marker{{ID: "m1"}}},
		{ID: "2", Title: "Alpha", Date: "2026-01-03", Rating100: 90, Is3D: false},
		{ID: "3", Title: "charlie", Date: "2026-01-02", Rating100: 100},
	}
	view := View{Scenes: scenes, Studios: []stash.Studio{{ID: "s1", ChildStudios: []stash.StudioRef{{ID: "s2"}}}}}
	tests := []struct {
		name   string
		filter Filter
		want   []string
	}{
		{"default date", Filter{FilterName: "default", SortName: "date"}, []string{"2", "3", "1"}},
		{"3d", Filter{FilterName: "3d", SortName: "date"}, []string{"1"}},
		{"2d", Filter{FilterName: "2d", SortName: "date"}, []string{"2", "3"}},
		{"star exact 100", Filter{FilterName: "star", SortName: "title"}, []string{"1", "3"}},
		{"interactive", Filter{FilterName: "interactive", SortName: "date"}, []string{"1"}},
		{"markers", Filter{FilterName: "markers", SortName: "date"}, []string{"1"}},
		{"tag", Filter{FilterName: "tag", ID: "t1", SortName: "date"}, []string{"1"}},
		{"studio", Filter{FilterName: "studio", StudioID: "s1", SortName: "date"}, []string{"1"}},
		{"performer", Filter{FilterName: "performer", PerformerID: "p1", SortName: "date"}, []string{"1"}},
		{"title asc", Filter{FilterName: "default", SortName: "title"}, []string{"2", "1", "3"}},
	}
	for _, tt := range tests {
		got := SelectScenes(view, tt.filter)
		ids := make([]string, len(got))
		for i, s := range got {
			ids[i] = s.ID
		}
		if strings.Join(ids, ",") != strings.Join(tt.want, ",") {
			t.Errorf("%s: got %v want %v", tt.name, ids, tt.want)
		}
	}
}

func TestRandomFilterCapsAt30(t *testing.T) {
	var scenes []*stash.Scene
	for i := 0; i < 40; i++ {
		scenes = append(scenes, &stash.Scene{ID: string(rune('A' + i)), Title: "t"})
	}
	got := SelectScenes(View{Scenes: scenes}, Filter{FilterName: "random", SortName: "random"})
	if len(got) != 30 {
		t.Fatalf("random filter returned %d scenes, want 30", len(got))
	}
}

func TestConfigJSONRoundTripPreservesUnknownFields(t *testing.T) {
	raw := `{"config_studio":84,"filters":[{"name":"VR","type":"BUILTIN","filter_name":"3d","sort_name":"updated_at","enabled":true,"extra_filter":"x"}],"title_as_filename":true,"custom_key":"keep-me"}`
	var cfg Config
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.TitleAsFilename || len(cfg.Filters) != 1 || string(cfg.Filters[0].Extra["extra_filter"]) != `"x"` {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["custom_key"] != "keep-me" || m["config_studio"].(float64) != 84 || m["title_as_filename"] != true {
		t.Fatalf("lost top-level fields: %s", out)
	}
	filters := m["filters"].([]any)
	if filters[0].(map[string]any)["extra_filter"] != "x" {
		t.Fatalf("lost filter extra field: %s", out)
	}
}

func TestUpdateConfigPersistsAndRollsBackOnFailure(t *testing.T) {
	cfgJSON := `{"filters":[{"name":"Recent","type":"BUILTIN","filter_name":"default","sort_name":"date","enabled":true}],"title_as_filename":false}`
	f := &fakeStash{
		tags:    baseTags(),
		studios: []stash.Studio{{ID: "7", Name: ConfigStudioName, Details: cfgJSON}},
		scenes:  []stash.Scene{sampleScene("1", "Scene", "2026-01-01")},
	}
	st := New(f, "", time.Minute)
	if err := st.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := st.UpdateConfig(context.Background(), func(cfg *Config) error {
		cfg.Filters[0].Enabled = false
		cfg.TitleAsFilename = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.updateCalls != 1 {
		t.Fatalf("update calls = %d, want 1", f.updateCalls)
	}
	if st.View().Filters[0].Enabled || !st.View().Config.TitleAsFilename {
		t.Fatalf("config not applied: %+v", st.View().Config)
	}
	var saved Config
	if err := json.Unmarshal([]byte(f.lastDetails), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Filters[0].Enabled || !saved.TitleAsFilename {
		t.Fatalf("saved config wrong: %s", f.lastDetails)
	}

	f.updateErr = errors.New("stash down")
	if err := st.UpdateConfig(context.Background(), func(cfg *Config) error {
		cfg.Filters[0].Enabled = true
		return nil
	}); err == nil {
		t.Fatal("expected error")
	}
	if st.View().Filters[0].Enabled {
		t.Fatal("failed update should not be applied in memory")
	}
}

func TestUpdateConfigCreatesStudioWhenMissing(t *testing.T) {
	f := &fakeStash{tags: baseTags()}
	st := New(f, "", time.Minute)
	if err := st.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateConfig(context.Background(), func(cfg *Config) error {
		cfg.TitleAsFilename = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if f.createCalls != 1 || f.updateCalls != 1 {
		t.Fatalf("create=%d update=%d, want 1/1", f.createCalls, f.updateCalls)
	}
	var saved Config
	if err := json.Unmarshal([]byte(f.lastDetails), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Extra["config_studio"] == nil {
		t.Fatalf("config_studio id not stored: %s", f.lastDetails)
	}
}
