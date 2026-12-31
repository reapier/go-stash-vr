package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/reapier/go-stash-vr/internal/stash"
	"github.com/reapier/go-stash-vr/internal/store"
)

type webFake struct {
	tags        []stash.Tag
	studios     []stash.Studio
	performers  []stash.Performer
	scenes      []stash.Scene
	authUser    string
	authHash    string
	createCalls int
	updateCalls int
	lastDetails string
}

func (f *webFake) AllTags(context.Context) ([]stash.Tag, error) {
	return append([]stash.Tag(nil), f.tags...), nil
}
func (f *webFake) CreateTag(_ context.Context, name string) (*stash.Tag, error) {
	t := stash.Tag{ID: "new-" + name, Name: name}
	f.tags = append(f.tags, t)
	return &t, nil
}
func (f *webFake) AllStudios(context.Context) ([]stash.Studio, error) {
	return append([]stash.Studio(nil), f.studios...), nil
}
func (f *webFake) AllPerformers(context.Context) ([]stash.Performer, error) {
	return append([]stash.Performer(nil), f.performers...), nil
}
func (f *webFake) ScenesWithTag(_ context.Context, _ string, page, perPage int) ([]stash.Scene, int, error) {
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
func (f *webFake) Scene(_ context.Context, id string) (*stash.Scene, error) {
	for _, s := range f.scenes {
		if s.ID == id {
			cp := s
			return &cp, nil
		}
	}
	return nil, stash.ErrNotFound
}
func (f *webFake) GeneralAuth(context.Context) (string, string, error) {
	return f.authUser, f.authHash, nil
}
func (f *webFake) CreateStudio(_ context.Context, name, details string) (*stash.Studio, error) {
	f.createCalls++
	f.lastDetails = details
	st := stash.Studio{ID: "99", Name: name, Details: details}
	f.studios = append(f.studios, st)
	return &st, nil
}
func (f *webFake) UpdateStudio(_ context.Context, id, name, details string) (*stash.Studio, error) {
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
func fakeResponse(status int, ct, body string) *http.Response {
	h := http.Header{}
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
func (f *webFake) Fetch(_ context.Context, rawURL string) (*http.Response, error) {
	switch {
	case strings.HasSuffix(rawURL, "/scene/1/screenshot"):
		return fakeResponse(200, "image/jpeg", "jpegdata"), nil
	case strings.HasSuffix(rawURL, "/scene/2/screenshot"):
		return fakeResponse(200, "text/html", "<html>login</html>"), nil
	case strings.HasSuffix(rawURL, "/scene/3/screenshot"):
		return nil, errors.New("upstream down")
	case strings.HasSuffix(rawURL, "/scene/1/funscript"):
		return fakeResponse(200, "text/plain", "funscript"), nil
	case strings.HasSuffix(rawURL, "/scene/1/heatmap"):
		return fakeResponse(200, "image/png", "heatmap"), nil
	default:
		return fakeResponse(404, "text/plain", "not found"), nil
	}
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

func defaultFake() *webFake {
	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	cfgDetails := `{"filters":[{"name":"Recent","type":"BUILTIN","filter_name":"default","sort_name":"date","enabled":true},{"name":"2D","type":"BUILTIN","filter_name":"2d","sort_name":"date","enabled":false}],"title_as_filename":false}`
	return &webFake{
		tags: baseTags(),
		studios: []stash.Studio{
			{ID: "5", Name: "Studio One", Details: "EXPORT_DEOVR"},
			{ID: "7", Name: store.ConfigStudioName, Details: cfgDetails},
		},
		performers: []stash.Performer{
			{ID: "9", Name: "Alice", Tags: []stash.Tag{{ID: "1", Name: "export_deovr"}}},
		},
		scenes: []stash.Scene{
			{
				ID: "1", Title: "Scene One", Details: "A description", Date: "2026-01-02",
				Rating100: 100, Interactive: true, UpdatedAt: "2026-01-02T00:00:00Z",
				Files: []stash.File{{Basename: "SceneOne.mp4", Size: 2048, Duration: 120, Width: 1920, Height: 1080}},
				Paths: stash.Paths{
					Screenshot:         "https://stash.example/scene/1/screenshot",
					Preview:            "https://stash.example/scene/1/preview",
					Stream:             "https://stash.example/scene/1/stream",
					Funscript:          "https://stash.example/scene/1/funscript",
					InteractiveHeatmap: "https://stash.example/scene/1/heatmap",
				},
				Performers: []stash.PerformerRef{{ID: "9", Name: "Alice"}},
				Studio:     &stash.StudioRef{ID: "5", Name: "Studio One"},
				Tags: []stash.Tag{
					{ID: "1", Name: "export_deovr"},
					{ID: "tag-VR", Name: "VR"},
					{ID: "tag-DOME", Name: "DOME"},
					{ID: "tag-SBS", Name: "SBS"},
				},
				SceneMarkers: []stash.Marker{{ID: "m1", Title: "Marker", Seconds: 65}},
			},
			{
				ID: "2", Title: "Scene Two", Date: "2026-01-01",
				Files: []stash.File{{Basename: "SceneTwo.mp4", Size: 1024, Duration: 60, Width: 1920, Height: 1080}},
				Paths: stash.Paths{
					Screenshot: "https://stash.example/scene/2/screenshot",
					Preview:    "https://stash.example/scene/2/preview",
					Stream:     "https://stash.example/scene/2/stream",
				},
				Tags: []stash.Tag{{ID: "1", Name: "export_deovr"}},
			},
			{
				ID: "3", Title: "Scene Three", Date: "2025-12-31",
				Files: []stash.File{{Basename: "SceneThree.mp4", Duration: 30}},
				Paths: stash.Paths{Screenshot: "https://stash.example/scene/3/screenshot", Stream: "https://stash.example/scene/3/stream"},
				Tags:  []stash.Tag{{ID: "1", Name: "export_deovr"}},
			},
		},
		authUser: "reapier",
		authHash: string(hash),
	}
}

func newTestServer(t *testing.T, apiKey string) (*Server, *webFake) {
	t.Helper()
	f := defaultFake()
	st := store.New(f, apiKey, time.Minute)
	if err := st.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, apiKey, "https://stash.xena.toptee.win/graphql", "test-secret")
	return srv, f
}

func doForm(h http.Handler, method, path string, form url.Values, cookie *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rr := doForm(h, http.MethodPost, "/login", url.Values{"username": {"reapier"}, "password": {"secret"}}, nil, nil)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("login status = %d, body=%s", rr.Code, rr.Body.String())
	}
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("login did not set session cookie")
	return nil
}

func TestLoginFlowAndProtectedRoot(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()

	rr := doForm(h, http.MethodGet, "/", nil, nil, nil)
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/login" {
		t.Fatalf("root without cookie = %d %q", rr.Code, rr.Header().Get("Location"))
	}
	rr = doForm(h, http.MethodPost, "/login", url.Values{"username": {"reapier"}, "password": {"wrong"}}, nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "Invalid username or password") {
		t.Fatalf("bad login = %d %s", rr.Code, rr.Body.String())
	}
	cookie := loginCookie(t, h)
	if !cookie.HttpOnly || cookie.MaxAge <= 0 || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", cookie)
	}
	rr = doForm(h, http.MethodGet, "/", nil, cookie, nil)
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/filter/Recent" {
		t.Fatalf("root with cookie = %d %q", rr.Code, rr.Header().Get("Location"))
	}
}

func TestSecureCookieHonoursForwardedProto(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()
	rr := doForm(h, http.MethodPost, "/login", url.Values{"username": {"reapier"}, "password": {"secret"}}, nil, map[string]string{"X-Forwarded-Proto": "https"})
	var cookie *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookieName {
			cookie = c
		}
	}
	if cookie == nil || !cookie.Secure {
		t.Fatalf("expected secure cookie behind https proxy; got %+v", cookie)
	}
}

func TestDeoVRListAndSceneContract(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()

	rr := doForm(h, http.MethodGet, "/deovr", nil, nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("deovr no auth status = %d", rr.Code)
	}
	var loginResp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp["authorized"] != "0" {
		t.Fatalf("authorized = %#v, want string 0", loginResp["authorized"])
	}
	scenes := loginResp["scenes"].([]any)
	if scenes[0].(map[string]any)["name"] != "Login required" {
		t.Fatalf("expected login required: %s", rr.Body.String())
	}

	headers := map[string]string{
		"X-Forwarded-Proto": "https",
		"X-Forwarded-Host":  "xvr.xena.toptee.win",
	}
	rr = doForm(h, http.MethodPost, "/deovr", url.Values{"login": {"reapier"}, "password": {"secret"}}, nil, headers)
	if rr.Code != http.StatusOK {
		t.Fatalf("deovr login form status = %d", rr.Code)
	}
	var listResp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp["authorized"] != "1" {
		t.Fatalf("authorized = %#v, want string 1", listResp["authorized"])
	}
	groups := listResp["scenes"].([]any)
	var recent map[string]any
	for _, g := range groups {
		m := g.(map[string]any)
		if m["name"] == "Recent" {
			recent = m
		}
		if m["name"] == "2D" {
			t.Fatalf("disabled 2D filter should not appear in DeoVR list")
		}
	}
	if recent == nil {
		t.Fatalf("Recent group missing: %s", rr.Body.String())
	}
	items := recent["list"].([]any)
	if len(items) != 3 {
		t.Fatalf("Recent items = %d, want 3", len(items))
	}
	first := items[0].(map[string]any)
	if first["video_url"] != "https://xvr.xena.toptee.win/deovr/1" {
		t.Fatalf("video_url = %v", first["video_url"])
	}
	if first["thumbnailUrl"] != "https://xvr.xena.toptee.win/thumb/1" {
		t.Fatalf("thumbnailUrl = %v", first["thumbnailUrl"])
	}
	if first["title"] != "Scene One" || first["videoLength"].(float64) != 120 {
		t.Fatalf("unexpected scene item: %v", first)
	}

	// After the scene route sets the session cookie, /deovr reports
	// authorized "0" (preserved legacy quirk) and still returns scenes.
	cookie := loginCookie(t, h)
	rr = doForm(h, http.MethodGet, "/deovr", nil, cookie, nil)
	var loggedInList map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &loggedInList); err != nil {
		t.Fatal(err)
	}
	if loggedInList["authorized"] != "0" || len(loggedInList["scenes"].([]any)) == 0 {
		t.Fatalf("logged-in list wrong: %s", rr.Body.String())
	}

	// Scene JSON via .json suffix and form credentials sets session.
	rr = doForm(h, http.MethodPost, "/deovr/1.json", url.Values{"login": {"reapier"}, "password": {"secret"}}, nil, headers)
	if rr.Code != http.StatusOK {
		t.Fatalf("scene status = %d body=%s", rr.Code, rr.Body.String())
	}
	var scene map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &scene); err != nil {
		t.Fatal(err)
	}
	if scene["id"] != "1" || scene["title"] != "Scene One" || scene["authorized"].(float64) != 1 {
		t.Fatalf("unexpected scene: %v", scene)
	}
	if scene["description"] != "A description" || scene["videoLength"].(float64) != 120 {
		t.Fatalf("unexpected scene fields: %v", scene)
	}
	if scene["videoPreview"] != "https://stash.example/scene/1/preview?apikey=test-key" {
		t.Fatalf("videoPreview = %v", scene["videoPreview"])
	}
	enc := scene["encodings"].([]any)[0].(map[string]any)
	if enc["name"] != "stream" {
		t.Fatalf("encodings = %v", scene["encodings"])
	}
	src := enc["videoSources"].([]any)[0].(map[string]any)
	if src["url"] != "https://stash.example/scene/1/stream" || src["resolution"].(float64) != 1080 {
		t.Fatalf("video source = %v", src)
	}
	if scene["is3d"] != true || scene["screenType"] != "dome" || scene["stereoMode"] != "sbs" {
		t.Fatalf("VR metadata = %v", scene)
	}
	stamps := scene["timeStamps"].([]any)
	if len(stamps) != 1 || stamps[0].(map[string]any)["name"] != "Marker" {
		t.Fatalf("timeStamps = %v", scene["timeStamps"])
	}
	actors := scene["actors"].([]any)
	if len(actors) != 1 || actors[0].(map[string]any)["name"] != "Alice" {
		t.Fatalf("actors = %v", scene["actors"])
	}
	if scene["isScripted"] != true {
		t.Fatalf("isScripted = %v", scene["isScripted"])
	}
	flesh := scene["fleshlight"].([]any)[0].(map[string]any)
	if flesh["title"] != "SceneOne.funscript" || flesh["url"] != "https://xvr.xena.toptee.win/script_proxy/1" {
		t.Fatalf("fleshlight = %v", flesh)
	}
	if scene["thumbnailUrl"] != "https://xvr.xena.toptee.win/thumb/1" {
		t.Fatalf("thumbnailUrl = %v", scene["thumbnailUrl"])
	}
	var setCookie bool
	for _, c := range rr.Result().Cookies() {
		if c.Name == sessionCookieName {
			setCookie = true
		}
	}
	if !setCookie {
		t.Fatal("scene route did not set session cookie after form login")
	}

	// Unknown scene returns 404 JSON.
	rr = doForm(h, http.MethodGet, "/deovr/999", nil, cookie, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("unknown scene status = %d", rr.Code)
	}
}

func TestDeoVRAvailableWithoutAPIKey(t *testing.T) {
	srv, _ := newTestServer(t, "")
	h := srv.Handler()
	rr := doForm(h, http.MethodGet, "/deovr/1", nil, nil, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var scene map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &scene); err != nil {
		t.Fatal(err)
	}
	if scene["authorized"].(float64) != 1 {
		t.Fatalf("authorized = %v", scene["authorized"])
	}
	if scene["videoPreview"] != "https://stash.example/scene/1/preview" {
		t.Fatalf("videoPreview = %v", scene["videoPreview"])
	}
	rr = doForm(h, http.MethodGet, "/login", nil, nil, nil)
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/" {
		t.Fatalf("login should redirect when auth disabled: %d %q", rr.Code, rr.Header().Get("Location"))
	}
}

func TestIndexNavHidesDisabledFilters(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()
	cookie := loginCookie(t, h)
	rr := doForm(h, http.MethodGet, "/filter/Recent", nil, cookie, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("filter page status = %d", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, `href="/filter/2D"`) {
		t.Fatal("disabled filter 2D should be hidden from nav")
	}
	if !strings.Contains(body, `href="/filter/Recent"`) || !strings.Contains(body, "Scene One") {
		t.Fatalf("missing nav or scene: %s", body)
	}
}

func TestSceneDetailLinksAndReadOnly(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()
	cookie := loginCookie(t, h)
	rr := doForm(h, http.MethodGet, "/scene/1", nil, cookie, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("scene page status = %d", rr.Code)
	}
	body := rr.Body.String()
	for _, want := range []string{
		"Scene One",
		`href="https://stash.xena.toptee.win/performers/9"`,
		`href="https://stash.xena.toptee.win/studios/5"`,
		`href="https://stash.xena.toptee.win/tags/1"`,
		`target="_blank"`,
		"/image/1",
		"/heatmap_proxy/1",
		"Marker",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("scene page missing %q", want)
		}
	}
	if strings.Contains(body, "<form") {
		t.Error("detail page should be read-only")
	}
	if strings.Contains(body, "deovr://") {
		t.Error("DeoVR launch links should be dropped")
	}
}

func TestConfigToggleAndTitleAsFilename(t *testing.T) {
	srv, f := newTestServer(t, "test-key")
	h := srv.Handler()
	cookie := loginCookie(t, h)

	rr := doForm(h, http.MethodGet, "/config", nil, cookie, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "Configuration") {
		t.Fatalf("config GET = %d", rr.Code)
	}

	rr = doForm(h, http.MethodPost, "/config", url.Values{"action": {"toggle"}, "filter": {"2D"}}, cookie, nil)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/config?saved=1" {
		t.Fatalf("toggle response = %d %q body=%s", rr.Code, rr.Header().Get("Location"), rr.Body.String())
	}
	if f.updateCalls != 1 {
		t.Fatalf("update calls = %d", f.updateCalls)
	}
	var saved store.Config
	if err := json.Unmarshal([]byte(f.lastDetails), &saved); err != nil {
		t.Fatal(err)
	}
	found2D := false
	for _, flt := range saved.Filters {
		if flt.Name == "2D" {
			found2D = true
			if !flt.Enabled {
				t.Fatal("2D filter should be enabled after toggle")
			}
		}
	}
	if !found2D {
		t.Fatal("2D filter missing from saved config")
	}

	rr = doForm(h, http.MethodPost, "/config", url.Values{"action": {"title_as_filename"}, "title_as_filename": {"true"}}, cookie, nil)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("title toggle response = %d body=%s", rr.Code, rr.Body.String())
	}
	var saved2 store.Config
	if err := json.Unmarshal([]byte(f.lastDetails), &saved2); err != nil {
		t.Fatal(err)
	}
	if !saved2.TitleAsFilename {
		t.Fatal("title_as_filename not saved")
	}

	rr = doForm(h, http.MethodGet, "/config?saved=1", nil, cookie, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "Saved.") {
		t.Fatalf("saved banner missing")
	}

	rr = doForm(h, http.MethodPost, "/config", url.Values{"action": {"bogus"}}, cookie, nil)
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("bogus action status = %d", rr.Code)
	}
}

func TestImageAndResourceProxies(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()

	rr := doForm(h, http.MethodGet, "/thumb/1", nil, nil, nil)
	if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "image/jpeg" || rr.Body.String() != "jpegdata" {
		t.Fatalf("image success = %d %q %q", rr.Code, rr.Header().Get("Content-Type"), rr.Body.String())
	}
	if rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rr.Header().Get("Cache-Control"))
	}
	rr = doForm(h, http.MethodGet, "/image/1", nil, nil, nil)
	if rr.Code != http.StatusOK || rr.Body.String() != "jpegdata" {
		t.Fatalf("/image alias failed: %d", rr.Code)
	}
	for _, path := range []string{"/image/2", "/image/3", "/image/999"} {
		rr = doForm(h, http.MethodGet, path, nil, nil, nil)
		if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/static/placeholder.svg" {
			t.Errorf("%s missing image = %d %q", path, rr.Code, rr.Header().Get("Location"))
		}
	}
	rr = doForm(h, http.MethodGet, "/script_proxy/1", nil, nil, nil)
	if rr.Code != http.StatusOK || rr.Body.String() != "funscript" {
		t.Fatalf("script proxy = %d %q", rr.Code, rr.Body.String())
	}
	rr = doForm(h, http.MethodGet, "/heatmap_proxy/1", nil, nil, nil)
	if rr.Code != http.StatusOK || rr.Body.String() != "heatmap" {
		t.Fatalf("heatmap proxy = %d %q", rr.Code, rr.Body.String())
	}
	rr = doForm(h, http.MethodGet, "/static/placeholder.svg", nil, nil, nil)
	if rr.Code != http.StatusOK || !strings.HasPrefix(rr.Header().Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("placeholder static = %d %q", rr.Code, rr.Header().Get("Content-Type"))
	}
}

func TestSessionManagerRejectsTampering(t *testing.T) {
	m := newSessionManager("secret")
	now := time.Unix(1000, 0)
	token := m.issue("alice", now)
	if user, ok := m.parse(token, now.Add(time.Hour)); !ok || user != "alice" {
		t.Fatalf("valid token rejected: %q %v", user, ok)
	}
	if _, ok := m.parse(token+"x", now); ok {
		t.Fatal("tampered token accepted")
	}
	if _, ok := m.parse(token, now.Add(sessionLifetime+time.Second)); ok {
		t.Fatal("expired token accepted")
	}
}

func TestHealthzAndNotFound(t *testing.T) {
	srv, _ := newTestServer(t, "test-key")
	h := srv.Handler()
	rr := doForm(h, http.MethodGet, "/healthz", nil, nil, nil)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"ok"`) {
		t.Fatalf("healthz = %d %s", rr.Code, rr.Body.String())
	}
	rr = doForm(h, http.MethodGet, "/does-not-exist", nil, nil, nil)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", rr.Code)
	}
}
