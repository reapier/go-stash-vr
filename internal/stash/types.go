package stash

import "strings"

// Tag is a Stash tag. Also used for the tag lists embedded in scenes,
// performers, and markers; richer fields are absent where Stash does not
// return them.
type Tag struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases,omitempty"`
	Children []Tag    `json:"children,omitempty"`
}

type StudioRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Studio struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Details      string      `json:"details"`
	ChildStudios []StudioRef `json:"child_studios,omitempty"`
}

type PerformerRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Performer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Tags []Tag  `json:"tags,omitempty"`
}

type File struct {
	Basename   string  `json:"basename"`
	Size       int64   `json:"size"`
	Duration   float64 `json:"duration"`
	VideoCodec string  `json:"video_codec,omitempty"`
	AudioCodec string  `json:"audio_codec,omitempty"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
}

type Paths struct {
	Screenshot         string `json:"screenshot"`
	Preview            string `json:"preview"`
	Stream             string `json:"stream"`
	Webp               string `json:"webp,omitempty"`
	Sprite             string `json:"sprite,omitempty"`
	Funscript          string `json:"funscript,omitempty"`
	InteractiveHeatmap string `json:"interactive_heatmap,omitempty"`
}

type Marker struct {
	ID         string  `json:"id"`
	Title      string  `json:"title"`
	Seconds    float64 `json:"seconds"`
	PrimaryTag *Tag    `json:"primary_tag,omitempty"`
}

type Scene struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	Details          string         `json:"details"`
	Date             string         `json:"date"`
	Organized        bool           `json:"organized"`
	Rating100        int            `json:"rating100"`
	OCounter         int            `json:"o_counter"`
	Interactive      bool           `json:"interactive"`
	InteractiveSpeed *int           `json:"interactive_speed,omitempty"`
	UpdatedAt        string         `json:"updated_at"`
	CreatedAt        string         `json:"created_at"`
	LastPlayedAt     string         `json:"last_played_at,omitempty"`
	ResumeTime       float64        `json:"resume_time,omitempty"`
	PlayDuration     float64        `json:"play_duration,omitempty"`
	PlayCount        int            `json:"play_count"`
	Files            []File         `json:"files"`
	Paths            Paths          `json:"paths"`
	Performers       []PerformerRef `json:"performers"`
	Studio           *StudioRef     `json:"studio"`
	Tags             []Tag          `json:"tags"`
	SceneMarkers     []Marker       `json:"scene_markers"`

	// Derived fields, not part of the GraphQL response.
	File       File   `json:"-"`
	Is3D       bool   `json:"-"`
	ScreenType string `json:"-"`
	StereoMode string `json:"-"`
	Thumb      string `json:"-"`
	Image      string `json:"-"`
	Heatmap    string `json:"-"`
}

// PrepareScene fills the derived fields the web UI and DeoVR handlers need.
func PrepareScene(s *Scene, apiKey string) {
	if s == nil {
		return
	}
	if len(s.Files) > 0 {
		s.File = s.Files[0]
	} else {
		s.File = File{}
	}
	DeriveSceneType(s)
	s.Thumb = "/thumb/" + s.ID
	s.Image = "/image/" + s.ID
	if apiKey != "" {
		s.Heatmap = "/heatmap_proxy/" + s.ID
	} else {
		s.Heatmap = s.Paths.InteractiveHeatmap
	}
}

// DeriveSceneType mirrors the legacy filename/tag heuristics.
func DeriveSceneType(s *Scene) {
	if s == nil {
		return
	}
	tagNames := make(map[string]bool, len(s.Tags))
	for _, t := range s.Tags {
		tagNames[t.Name] = true
	}
	is3d := false
	screenType := "flat"
	stereo := ""
	for _, f := range s.Files {
		b := f.Basename
		switch {
		case strings.Contains(b, "180_180x180_3dh_LR"):
			is3d, screenType, stereo = true, "dome", "sbs"
		case strings.Contains(b, "_MKX200"):
			is3d, screenType, stereo = true, "mkx200", "sbs"
		case strings.Contains(b, "_FISHEYE190"):
			is3d, screenType, stereo = true, "rf52", "sbs"
		default:
			is3d, screenType = false, "flat"
		}
		if tagNames["SBS"] {
			stereo = "sbs"
		} else if tagNames["TB"] {
			stereo = "tb"
		}
		switch {
		case tagNames["FLAT"]:
			is3d, screenType = false, "flat"
		case tagNames["DOME"]:
			is3d, screenType = true, "dome"
		case tagNames["SPHERE"]:
			is3d, screenType = true, "sphere"
		case tagNames["MKX200"]:
			is3d, screenType = true, "mkx200"
		case tagNames["200°"]:
			is3d, screenType = true, "mkx200"
		case tagNames["MKX220"]:
			is3d, screenType = true, "mkx220"
		case tagNames["VRCA220"]:
			is3d, screenType = true, "vrca220"
		case tagNames["RF52"]:
			is3d, screenType = true, "rf52"
		case tagNames["190°"]:
			is3d, screenType = true, "rf52"
		case tagNames["FISHEYE"]:
			is3d, screenType = true, "fisheye"
		}
		if tagNames["MONO"] {
			is3d = false
			stereo = ""
		}
	}
	s.Is3D = is3d
	s.ScreenType = screenType
	s.StereoMode = stereo
}

func (s *Scene) TitleOrFilename(titleAsFilename bool) string {
	if s == nil {
		return ""
	}
	if titleAsFilename && len(s.Files) > 0 && s.Files[0].Basename != "" {
		return s.Files[0].Basename
	}
	return s.Title
}
