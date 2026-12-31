package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/reapier/go-stash-vr/internal/stash"
)

const ConfigStudioName = "vr-companion-config"

var requiredTags = []string{
	"VR", "SBS", "TB", "export_deovr", "FLAT", "DOME", "SPHERE",
	"FISHEYE", "MKX200", "Favorite", "MONO", "MKX220", "VRCA220",
}

// Stash is the subset of Stash operations the store needs. It is an interface
// so tests can use a fake.
type Stash interface {
	AllTags(ctx context.Context) ([]stash.Tag, error)
	CreateTag(ctx context.Context, name string) (*stash.Tag, error)
	AllStudios(ctx context.Context) ([]stash.Studio, error)
	AllPerformers(ctx context.Context) ([]stash.Performer, error)
	ScenesWithTag(ctx context.Context, tagID string, page, perPage int) ([]stash.Scene, int, error)
	Scene(ctx context.Context, id string) (*stash.Scene, error)
	GeneralAuth(ctx context.Context) (username, passwordHash string, err error)
	CreateStudio(ctx context.Context, name, details string) (*stash.Studio, error)
	UpdateStudio(ctx context.Context, id, name, details string) (*stash.Studio, error)
	Fetch(ctx context.Context, rawURL string) (*http.Response, error)
}

// View is an immutable snapshot for request handlers and tests.
type View struct {
	Scenes      []*stash.Scene
	ScenesByID  map[string]*stash.Scene
	Filters     []Filter
	Config      Config
	Tags        []stash.Tag
	Studios     []stash.Studio
	Performers  []stash.Performer
	FavoriteTag *stash.Tag
	RefreshedAt time.Time
	LastError   string
}

// Store keeps the in-memory Stash snapshot and serialises refreshes with
// config writes.
type Store struct {
	client          Stash
	apiKey          string
	refreshInterval time.Duration

	// opMu serialises full refreshes and config writes so a slow refresh
	// cannot overwrite a newer live config change.
	opMu sync.Mutex
	mu   sync.RWMutex

	scenes         []*stash.Scene
	scenesByID     map[string]*stash.Scene
	filters        []Filter
	config         Config
	tags           []stash.Tag
	studios        []stash.Studio
	performers     []stash.Performer
	favoriteTag    *stash.Tag
	configStudioID string
	authUsername   string
	authHash       string
	refreshedAt    time.Time
	lastError      string
}

func New(client Stash, apiKey string, refreshInterval time.Duration) *Store {
	if refreshInterval <= 0 {
		refreshInterval = 5 * time.Minute
	}
	cfg := Config{Filters: DefaultFilters()}
	return &Store{
		client:          client,
		apiKey:          apiKey,
		refreshInterval: refreshInterval,
		scenesByID:      map[string]*stash.Scene{},
		filters:         append([]Filter(nil), cfg.Filters...),
		config:          cfg,
	}
}

func (s *Store) AuthRequired() bool { return s.apiKey != "" }

func (s *Store) Username() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.authUsername
}

func (s *Store) CheckCredentials(username, password string) bool {
	s.mu.RLock()
	user, hash := s.authUsername, s.authHash
	s.mu.RUnlock()
	if user == "" || hash == "" || username != user {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func (s *Store) Fetch(ctx context.Context, rawURL string) (*http.Response, error) {
	return s.client.Fetch(ctx, rawURL)
}

func (s *Store) View() View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	filters := append([]Filter(nil), s.filters...)
	return View{
		Scenes:      append([]*stash.Scene(nil), s.scenes...),
		ScenesByID:  s.scenesByID,
		Filters:     filters,
		Config:      s.config,
		Tags:        append([]stash.Tag(nil), s.tags...),
		Studios:     append([]stash.Studio(nil), s.studios...),
		Performers:  append([]stash.Performer(nil), s.performers...),
		FavoriteTag: s.favoriteTag,
		RefreshedAt: s.refreshedAt,
		LastError:   s.lastError,
	}
}

// Refresh fetches a new snapshot and publishes it atomically. On failure the
// previous snapshot remains available and the error is exposed via View.
func (s *Store) Refresh(ctx context.Context) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if err := s.refreshLocked(ctx); err != nil {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		return err
	}
	return nil
}

// Run refreshes immediately and then every refresh interval until ctx ends.
func (s *Store) Run(ctx context.Context) {
	for {
		if err := s.Refresh(ctx); err != nil {
			slog.Warn("stash refresh failed", "err", err)
		}
		t := time.NewTimer(s.refreshInterval)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (s *Store) refreshLocked(ctx context.Context) error {
	var (
		authUser, authHash string
		err                error
	)
	if s.apiKey != "" {
		authUser, authHash, err = s.client.GeneralAuth(ctx)
		if err != nil {
			return fmt.Errorf("fetch Stash auth configuration: %w", err)
		}
	}

	tags, err := s.client.AllTags(ctx)
	if err != nil {
		return fmt.Errorf("fetch tags: %w", err)
	}
	tags, err = s.bootstrapTags(ctx, tags)
	if err != nil {
		return err
	}

	studios, err := s.client.AllStudios(ctx)
	if err != nil {
		return fmt.Errorf("fetch studios: %w", err)
	}
	performers, err := s.client.AllPerformers(ctx)
	if err != nil {
		return fmt.Errorf("fetch performers: %w", err)
	}

	var exportTag *stash.Tag
	for i := range tags {
		if tags[i].Name == "export_deovr" {
			exportTag = &tags[i]
			break
		}
	}
	if exportTag == nil {
		return errors.New("required Stash tag export_deovr is missing")
	}

	const perPage = 100
	var all []*stash.Scene
	total := 0
	for page := 1; page <= 1000; page++ {
		scenes, count, err := s.client.ScenesWithTag(ctx, exportTag.ID, page, perPage)
		if err != nil {
			return fmt.Errorf("fetch scenes page %d: %w", page, err)
		}
		if page == 1 {
			total = count
		}
		for i := range scenes {
			stash.PrepareScene(&scenes[i], s.apiKey)
			all = append(all, &scenes[i])
		}
		if len(all) >= total || len(scenes) < perPage {
			break
		}
	}

	cfg := Config{}
	configStudioID := ""
	for _, st := range studios {
		if st.Name != ConfigStudioName {
			continue
		}
		configStudioID = st.ID
		if strings.TrimSpace(st.Details) != "" {
			if err := json.Unmarshal([]byte(st.Details), &cfg); err != nil {
				slog.Warn("invalid vr-companion-config JSON; using defaults", "err", err)
				cfg = Config{}
			}
		}
		break
	}
	MergeDefaults(&cfg)
	SetConfigStudioID(&cfg, configStudioID)
	SyncDynamicFilters(&cfg, tags, studios, performers)

	byID := make(map[string]*stash.Scene, len(all))
	for _, sc := range all {
		byID[sc.ID] = sc
	}

	var favorite *stash.Tag
	for i := range tags {
		fav := strings.EqualFold(tags[i].Name, "favorite")
		if !fav {
			for _, a := range tags[i].Aliases {
				if strings.EqualFold(a, "favorite") {
					fav = true
					break
				}
			}
		}
		if fav {
			t := tags[i]
			favorite = &t
			break
		}
	}

	s.mu.Lock()
	s.scenes = all
	s.scenesByID = byID
	s.filters = append([]Filter(nil), cfg.Filters...)
	s.config = cfg
	s.tags = append([]stash.Tag(nil), tags...)
	s.studios = append([]stash.Studio(nil), studios...)
	s.performers = append([]stash.Performer(nil), performers...)
	s.favoriteTag = favorite
	s.configStudioID = configStudioID
	s.authUsername = authUser
	s.authHash = authHash
	s.refreshedAt = time.Now()
	s.lastError = ""
	s.mu.Unlock()
	return nil
}

func (s *Store) bootstrapTags(ctx context.Context, tags []stash.Tag) ([]stash.Tag, error) {
	existing := make(map[string]bool, len(tags))
	for _, t := range tags {
		existing[strings.ToLower(t.Name)] = true
	}
	created := false
	for _, name := range requiredTags {
		if existing[strings.ToLower(name)] {
			continue
		}
		if _, err := s.client.CreateTag(ctx, name); err != nil {
			slog.Warn("could not create Stash tag", "tag", name, "err", err)
			continue
		}
		existing[strings.ToLower(name)] = true
		created = true
	}
	if !created {
		return tags, nil
	}
	updated, err := s.client.AllTags(ctx)
	if err != nil {
		return nil, fmt.Errorf("refetch tags after bootstrap: %w", err)
	}
	return updated, nil
}

// UpdateConfig applies mutate to a copy, persists it to the
// vr-companion-config studio in Stash, and only then publishes it in memory.
func (s *Store) UpdateConfig(ctx context.Context, mutate func(*Config) error) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.RLock()
	cfg := s.config.Clone()
	studioID := s.configStudioID
	s.mu.RUnlock()

	if err := mutate(&cfg); err != nil {
		return err
	}
	details, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	if studioID == "" {
		st, err := s.client.CreateStudio(ctx, ConfigStudioName, string(details))
		if err != nil {
			return err
		}
		studioID = st.ID
		SetConfigStudioID(&cfg, studioID)
		details, err = json.Marshal(cfg)
		if err != nil {
			return err
		}
		if _, err := s.client.UpdateStudio(ctx, studioID, ConfigStudioName, string(details)); err != nil {
			return err
		}
	} else {
		if _, err := s.client.UpdateStudio(ctx, studioID, ConfigStudioName, string(details)); err != nil {
			return err
		}
	}

	s.mu.Lock()
	s.config = cfg
	s.filters = append([]Filter(nil), cfg.Filters...)
	s.configStudioID = studioID
	s.mu.Unlock()
	return nil
}

// FindSceneFresh fetches a scene live from Stash and falls back to the
// in-memory snapshot when that fails.
func (s *Store) FindSceneFresh(ctx context.Context, id string) (*stash.Scene, error) {
	scene, err := s.client.Scene(ctx, id)
	if err == nil {
		stash.PrepareScene(scene, s.apiKey)
		return scene, nil
	}
	s.mu.RLock()
	cached := s.scenesByID[id]
	s.mu.RUnlock()
	if cached != nil {
		if !errors.Is(err, stash.ErrNotFound) {
			slog.Warn("fresh scene lookup failed; using cached scene", "scene", id, "err", err)
		}
		return cached, nil
	}
	if err == nil {
		err = stash.ErrNotFound
	}
	return nil, err
}
