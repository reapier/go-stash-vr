package store

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/reapier/go-stash-vr/internal/stash"
)

// Filter is one entry in the Stash vr-companion-config filter list. Unknown
// JSON fields are preserved so the config can round-trip with the Python app.
type Filter struct {
	Name        string
	Type        string
	FilterName  string
	SortName    string
	Enabled     bool
	ID          string
	StudioID    string
	PerformerID string
	Extra       map[string]json.RawMessage
}

func (f Filter) Clone() Filter {
	out := f
	out.Extra = cloneRawMap(f.Extra)
	return out
}

func (f *Filter) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	take := func(key string, dst any) {
		if v, ok := raw[key]; ok {
			_ = json.Unmarshal(v, dst)
			delete(raw, key)
		}
	}
	take("name", &f.Name)
	take("type", &f.Type)
	take("filter_name", &f.FilterName)
	take("sort_name", &f.SortName)
	take("enabled", &f.Enabled)
	take("id", &f.ID)
	take("studio_id", &f.StudioID)
	take("performer_id", &f.PerformerID)
	f.Extra = raw
	return nil
}

func (f Filter) MarshalJSON() ([]byte, error) {
	m := make(map[string]json.RawMessage, len(f.Extra)+9)
	for k, v := range f.Extra {
		m[k] = v
	}
	add := func(k string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			return
		}
		m[k] = b
	}
	add("name", f.Name)
	if f.Type != "" {
		add("type", f.Type)
	}
	if f.FilterName != "" {
		add("filter_name", f.FilterName)
	}
	if f.SortName != "" {
		add("sort_name", f.SortName)
	}
	add("enabled", f.Enabled)
	if f.ID != "" {
		add("id", f.ID)
	}
	if f.StudioID != "" {
		add("studio_id", f.StudioID)
	}
	if f.PerformerID != "" {
		add("performer_id", f.PerformerID)
	}
	return json.Marshal(m)
}

// Config is the JSON stored in the details field of the vr-companion-config
// studio in Stash.
type Config struct {
	Filters         []Filter
	TitleAsFilename bool
	Extra           map[string]json.RawMessage
}

func (c Config) Clone() Config {
	out := Config{
		TitleAsFilename: c.TitleAsFilename,
		Extra:           cloneRawMap(c.Extra),
	}
	out.Filters = make([]Filter, len(c.Filters))
	for i, f := range c.Filters {
		out.Filters[i] = f.Clone()
	}
	return out
}

func (c *Config) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	if v, ok := raw["filters"]; ok {
		if err := json.Unmarshal(v, &c.Filters); err != nil {
			return fmt.Errorf("config filters: %w", err)
		}
		delete(raw, "filters")
	}
	if v, ok := raw["title_as_filename"]; ok {
		if err := json.Unmarshal(v, &c.TitleAsFilename); err != nil {
			return fmt.Errorf("config title_as_filename: %w", err)
		}
		delete(raw, "title_as_filename")
	}
	c.Extra = raw
	return nil
}

func (c Config) MarshalJSON() ([]byte, error) {
	m := make(map[string]json.RawMessage, len(c.Extra)+2)
	for k, v := range c.Extra {
		m[k] = v
	}
	filters, err := json.Marshal(c.Filters)
	if err != nil {
		return nil, err
	}
	m["filters"] = filters
	title, err := json.Marshal(c.TitleAsFilename)
	if err != nil {
		return nil, err
	}
	m["title_as_filename"] = title
	return json.Marshal(m)
}

func cloneRawMap(in map[string]json.RawMessage) map[string]json.RawMessage {
	if in == nil {
		return nil
	}
	out := make(map[string]json.RawMessage, len(in))
	for k, v := range in {
		out[k] = append(json.RawMessage(nil), v...)
	}
	return out
}

// DefaultFilters are the built-in filters in their legacy default order.
func DefaultFilters() []Filter {
	return []Filter{
		{Name: "Recent", Type: "BUILTIN", FilterName: "default", SortName: "date", Enabled: true},
		{Name: "VR", Type: "BUILTIN", FilterName: "3d", SortName: "date", Enabled: true},
		{Name: "2D", Type: "BUILTIN", FilterName: "2d", SortName: "date", Enabled: true},
		{Name: "5star", Type: "BUILTIN", FilterName: "star", SortName: "date", Enabled: true},
		{Name: "Random", Type: "BUILTIN", FilterName: "random", SortName: "random", Enabled: true},
		{Name: "Interactive", Type: "BUILTIN", FilterName: "interactive", SortName: "date", Enabled: true},
		{Name: "Markers", Type: "BUILTIN", FilterName: "markers", SortName: "date", Enabled: false},
	}
}

// MergeDefaults appends any missing built-in filters, preserving stored order
// and enabled/sort settings.
func MergeDefaults(cfg *Config) {
	for _, def := range DefaultFilters() {
		found := false
		for _, f := range cfg.Filters {
			if f.Type == "BUILTIN" && f.Name == def.Name {
				found = true
				break
			}
		}
		if !found {
			cfg.Filters = append(cfg.Filters, def)
		}
	}
}

// SyncDynamicFilters keeps the pinned studio, performer, and tag filters in
// sync with the current Stash snapshot. Existing entries keep their order and
// settings; entries that no longer match Stash are removed (except built-ins).
func SyncDynamicFilters(cfg *Config, tags []stash.Tag, studios []stash.Studio, performers []stash.Performer) {
	desiredStudios := map[string]stash.Studio{}
	for _, s := range studios {
		if strings.Contains(s.Details, "EXPORT_DEOVR") {
			desiredStudios[s.ID] = s
		}
	}
	desiredPerformers := map[string]stash.Performer{}
	for _, p := range performers {
		for _, t := range p.Tags {
			if t.Name == "export_deovr" {
				desiredPerformers[p.ID] = p
				break
			}
		}
	}
	desiredTags := map[string]stash.Tag{}
	var exportTag *stash.Tag
	for i := range tags {
		if tags[i].Name == "export_deovr" {
			exportTag = &tags[i]
			break
		}
	}
	if exportTag != nil {
		for _, child := range exportTag.Children {
			desiredTags[child.ID] = child
		}
	}

	kept := make([]Filter, 0, len(cfg.Filters))
	haveStudio := map[string]bool{}
	havePerformer := map[string]bool{}
	haveTag := map[string]bool{}
	for _, f := range cfg.Filters {
		switch f.Type {
		case "STUDIO":
			if _, ok := desiredStudios[f.StudioID]; !ok {
				continue
			}
			haveStudio[f.StudioID] = true
		case "PERFORMER":
			if _, ok := desiredPerformers[f.PerformerID]; !ok {
				continue
			}
			havePerformer[f.PerformerID] = true
		case "TAG":
			if _, ok := desiredTags[f.ID]; !ok {
				continue
			}
			haveTag[f.ID] = true
		}
		kept = append(kept, f)
	}

	for _, s := range studios {
		if _, ok := desiredStudios[s.ID]; !ok || haveStudio[s.ID] {
			continue
		}
		kept = append(kept, Filter{
			Name: s.Name, Type: "STUDIO", StudioID: s.ID,
			FilterName: "studio", SortName: "date", Enabled: true,
		})
		haveStudio[s.ID] = true
	}
	for _, p := range performers {
		if _, ok := desiredPerformers[p.ID]; !ok || havePerformer[p.ID] {
			continue
		}
		kept = append(kept, Filter{
			Name: p.Name, Type: "PERFORMER", PerformerID: p.ID,
			FilterName: "performer", SortName: "date", Enabled: true,
		})
		havePerformer[p.ID] = true
	}
	if exportTag != nil {
		for _, child := range exportTag.Children {
			if _, ok := desiredTags[child.ID]; !ok || haveTag[child.ID] {
				continue
			}
			kept = append(kept, Filter{
				Name: child.Name, Type: "TAG", ID: child.ID,
				FilterName: "tag", SortName: "date", Enabled: true,
			})
			haveTag[child.ID] = true
		}
	}
	cfg.Filters = kept
}

func SetConfigStudioID(cfg *Config, studioID string) {
	if studioID == "" {
		return
	}
	if cfg.Extra == nil {
		cfg.Extra = map[string]json.RawMessage{}
	}
	if n, err := strconv.ParseInt(studioID, 10, 64); err == nil {
		cfg.Extra["config_studio"] = json.RawMessage(strconv.FormatInt(n, 10))
		return
	}
	b, _ := json.Marshal(studioID)
	cfg.Extra["config_studio"] = b
}

func FindFilter(filters []Filter, name string) (Filter, bool) {
	for _, f := range filters {
		if f.Name == name {
			return f, true
		}
	}
	return Filter{}, false
}
