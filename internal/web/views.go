package web

type BaseView struct {
	Title        string
	ShowNav      bool
	AuthRequired bool
	NavFilters   []NavFilter
	Banner       string
}

type NavFilter struct {
	Name   string
	URL    string
	Active bool
}

type IndexView struct {
	BaseView
	CurrentFilter string
	SceneCount    int
	Scenes        []SceneCardView
	EmptyMessage  string
}

type SceneCardView struct {
	ID              string
	Title           string
	ThumbURL        string
	HeatmapURL      string
	DurationLabel   string
	TypeLabel       string
	ProjectionLabel string
	PerformerText   string
	Interactive     bool
}

type DetailView struct {
	BaseView
	Scene SceneDetailView
}

type LinkView struct {
	Name string
	URL  string
}

type MarkerView struct {
	Title     string
	TimeLabel string
}

type SceneDetailView struct {
	ID              string
	Title           string
	Description     string
	ImageURL        string
	HeatmapURL      string
	Is3D            bool
	Interactive     bool
	TypeLabel       string
	ProjectionLabel string
	StereoLabel     string
	DurationLabel   string
	ResolutionLabel string
	SizeLabel       string
	RatingLabel     string
	Performers      []LinkView
	Studio          *LinkView
	Tags            []LinkView
	Markers         []MarkerView
}

type ConfigView struct {
	BaseView
	Filters         []ConfigFilterView
	TitleAsFilename bool
	Saved           bool
	Error           string
}

type ConfigFilterView struct {
	Name        string
	Type        string
	TypeLabel   string
	Enabled     bool
	CanUp       bool
	CanDown     bool
	ToggleLabel string
}

type LoginView struct {
	BaseView
	Error    string
	Username string
}

type ErrorView struct {
	BaseView
	Code    int
	Message string
}
