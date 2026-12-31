package stash

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

// Client is a minimal Stash GraphQL + resource HTTP client.
type Client struct {
	endpoint string
	apiKey   string
	http     *http.Client
}

func NewClient(endpoint, apiKey string, insecureTLS bool) *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecureTLS} //nolint:gosec // explicit user config
	return &Client{
		endpoint: endpoint,
		apiKey:   apiKey,
		http: &http.Client{
			Timeout:   30 * time.Second,
			Transport: tr,
		},
	}
}

func (c *Client) applyHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Connection", "keep-alive")
	req.Header.Set("User-Agent", "go-stash-vr/0.1.0")
	if c.apiKey != "" {
		req.Header.Set("ApiKey", c.apiKey)
	}
	if strings.HasPrefix(strings.ToLower(c.endpoint), "https://") {
		// Work around a historical Stash issue with proxies.
		req.Header.Set("X-Forwarded-Proto", "https")
	}
}

type gqlError struct {
	Message string `json:"message"`
}

type gqlEnvelope struct {
	Data   json.RawMessage `json:"data"`
	Errors []gqlError      `json:"errors"`
}

func (c *Client) doGraphQL(ctx context.Context, query string, variables map[string]any, out any) error {
	if variables == nil {
		variables = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{
		"query":     query,
		"variables": variables,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.applyHeaders(req)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("stash graphql: HTTP %d: %s", resp.StatusCode, truncate(string(payload), 300))
	}
	var env gqlEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		return fmt.Errorf("stash graphql: invalid response: %w", err)
	}
	if len(env.Errors) > 0 {
		msgs := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			msgs = append(msgs, e.Message)
		}
		return fmt.Errorf("stash graphql error: %s", strings.Join(msgs, "; "))
	}
	if out != nil {
		if len(env.Data) == 0 || string(env.Data) == "null" {
			return ErrNotFound
		}
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("stash graphql: decode data: %w", err)
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

const queryAllTags = `query {
  allTags { id name aliases children { id name } }
}`

func (c *Client) AllTags(ctx context.Context) ([]Tag, error) {
	var res struct {
		AllTags []Tag `json:"allTags"`
	}
	if err := c.doGraphQL(ctx, queryAllTags, nil, &res); err != nil {
		return nil, err
	}
	return res.AllTags, nil
}

const mutationTagCreate = `mutation tagCreate($input: TagCreateInput!) {
  tagCreate(input: $input) { id name aliases children { id name } }
}`

func (c *Client) CreateTag(ctx context.Context, name string) (*Tag, error) {
	var res struct {
		TagCreate Tag `json:"tagCreate"`
	}
	if err := c.doGraphQL(ctx, mutationTagCreate, map[string]any{
		"input": map[string]any{"name": name},
	}, &res); err != nil {
		return nil, err
	}
	t := res.TagCreate
	return &t, nil
}

const queryAllStudios = `query {
  allStudios { id name details child_studios { id name } }
}`

func (c *Client) AllStudios(ctx context.Context) ([]Studio, error) {
	var res struct {
		AllStudios []Studio `json:"allStudios"`
	}
	if err := c.doGraphQL(ctx, queryAllStudios, nil, &res); err != nil {
		return nil, err
	}
	return res.AllStudios, nil
}

const queryAllPerformers = `query {
  allPerformers { id name tags { id name } }
}`

func (c *Client) AllPerformers(ctx context.Context) ([]Performer, error) {
	var res struct {
		AllPerformers []Performer `json:"allPerformers"`
	}
	if err := c.doGraphQL(ctx, queryAllPerformers, nil, &res); err != nil {
		return nil, err
	}
	return res.AllPerformers, nil
}

const sceneFields = `
  id
  title
  details
  date
  organized
  rating100
  o_counter
  interactive
  interactive_speed
  updated_at
  created_at
  last_played_at
  resume_time
  play_duration
  play_count
  files {
    basename
    size
    duration
    video_codec
    audio_codec
    width
    height
  }
  paths {
    screenshot
    preview
    stream
    webp
    sprite
    funscript
    interactive_heatmap
  }
  performers { id name }
  studio { id name }
  tags { id name }
  scene_markers { id title seconds primary_tag { id name } }
`

const queryScenesWithTag = `query findScenes($scene_filter: SceneFilterType!, $filter: FindFilterType) {
  findScenes(scene_filter: $scene_filter, filter: $filter) {
    count
    scenes {` + sceneFields + `}
  }
}`

// ScenesWithTag fetches one page of scenes carrying the given tag.
func (c *Client) ScenesWithTag(ctx context.Context, tagID string, page, perPage int) ([]Scene, int, error) {
	var res struct {
		FindScenes struct {
			Count  int     `json:"count"`
			Scenes []Scene `json:"scenes"`
		} `json:"findScenes"`
	}
	vars := map[string]any{
		"scene_filter": map[string]any{
			"tags": map[string]any{
				"value":    []string{tagID},
				"depth":    0,
				"modifier": "INCLUDES_ALL",
			},
		},
		"filter": map[string]any{
			"sort":      "updated_at",
			"direction": "DESC",
			"page":      page,
			"per_page":  perPage,
		},
	}
	if err := c.doGraphQL(ctx, queryScenesWithTag, vars, &res); err != nil {
		return nil, 0, err
	}
	return res.FindScenes.Scenes, res.FindScenes.Count, nil
}

const queryFindScene = `query findScene($scene_id: ID!) {
  findScene(id: $scene_id) {` + sceneFields + `}
}`

func (c *Client) Scene(ctx context.Context, id string) (*Scene, error) {
	var res struct {
		FindScene *Scene `json:"findScene"`
	}
	if err := c.doGraphQL(ctx, queryFindScene, map[string]any{"scene_id": id}, &res); err != nil {
		return nil, err
	}
	if res.FindScene == nil {
		return nil, ErrNotFound
	}
	return res.FindScene, nil
}

const queryGeneralConfig = `query {
  configuration { general { username password } }
}`

func (c *Client) GeneralAuth(ctx context.Context) (username, passwordHash string, err error) {
	var res struct {
		Configuration struct {
			General struct {
				Username string `json:"username"`
				Password string `json:"password"`
			} `json:"general"`
		} `json:"configuration"`
	}
	if err := c.doGraphQL(ctx, queryGeneralConfig, nil, &res); err != nil {
		return "", "", err
	}
	return res.Configuration.General.Username, res.Configuration.General.Password, nil
}

const mutationStudioCreate = `mutation studioCreate($input: StudioCreateInput!) {
  studioCreate(input: $input) { id name details }
}`

func (c *Client) CreateStudio(ctx context.Context, name, details string) (*Studio, error) {
	var res struct {
		StudioCreate Studio `json:"studioCreate"`
	}
	if err := c.doGraphQL(ctx, mutationStudioCreate, map[string]any{
		"input": map[string]any{"name": name, "details": details},
	}, &res); err != nil {
		return nil, err
	}
	s := res.StudioCreate
	return &s, nil
}

const mutationStudioUpdate = `mutation studioUpdate($input: StudioUpdateInput!) {
  studioUpdate(input: $input) { id name details }
}`

func (c *Client) UpdateStudio(ctx context.Context, id, name, details string) (*Studio, error) {
	var res struct {
		StudioUpdate Studio `json:"studioUpdate"`
	}
	if err := c.doGraphQL(ctx, mutationStudioUpdate, map[string]any{
		"input": map[string]any{"id": id, "name": name, "details": details},
	}, &res); err != nil {
		return nil, err
	}
	s := res.StudioUpdate
	return &s, nil
}

// Fetch performs an authenticated GET against a Stash resource URL (screenshot,
// funscript, heatmap) using the same API key and TLS configuration.
func (c *Client) Fetch(ctx context.Context, rawURL string) (*http.Response, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, errors.New("empty resource URL")
	}
	target := rawURL
	if strings.HasPrefix(rawURL, "/") {
		if u, err := url.Parse(c.endpoint); err == nil {
			u.Path = rawURL
			u.RawQuery = ""
			target = u.String()
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", "go-stash-vr/0.1.0")
	if c.apiKey != "" {
		req.Header.Set("ApiKey", c.apiKey)
	}
	return c.http.Do(req)
}
