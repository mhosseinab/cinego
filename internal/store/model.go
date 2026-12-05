package store

// JSON field names are part of the public API: keep them stable.

// Title is the full record returned by `get title` and GET /titles/{tt}.
type Title struct {
	ID              string       `json:"id"`
	Kind            string       `json:"kind,omitempty"`
	PrimaryTitle    string       `json:"primaryTitle,omitempty"`
	OriginalTitle   string       `json:"originalTitle,omitempty"`
	IsAdult         bool         `json:"isAdult,omitempty"`
	StartYear       int          `json:"startYear,omitempty"`
	EndYear         int          `json:"endYear,omitempty"`
	RuntimeMinutes  int          `json:"runtimeMinutes,omitempty"`
	Genres          []string     `json:"genres,omitempty"`
	Rating          *float64     `json:"rating,omitempty"`
	Votes           int64        `json:"votes,omitempty"`
	EpisodeOf       *EpisodeOf   `json:"episodeOf,omitempty"`
	EpisodeCount    int          `json:"episodeCount,omitempty"`
	Directors       []PersonRef  `json:"directors,omitempty"`
	Writers         []PersonRef  `json:"writers,omitempty"`
	Principals      []Principal  `json:"principals,omitempty"`
	AlternateTitles []AltTitle   `json:"alternateTitles,omitempty"`
}

// EpisodeOf links an episode to its series.
type EpisodeOf struct {
	SeriesID string `json:"seriesId"`
	Season   *int   `json:"season,omitempty"`
	Episode  *int   `json:"episode,omitempty"`
}

// PersonRef is a person id with their name, when known.
type PersonRef struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Principal is one principal cast or crew credit.
type Principal struct {
	ID         string   `json:"id"`
	Name       string   `json:"name,omitempty"`
	Category   string   `json:"category,omitempty"`
	Job        string   `json:"job,omitempty"`
	Characters []string `json:"characters,omitempty"`
}

// AltTitle is one row of title.akas.
type AltTitle struct {
	Title           string   `json:"title"`
	Region          string   `json:"region,omitempty"`
	Language        string   `json:"language,omitempty"`
	Types           []string `json:"types,omitempty"`
	Attributes      []string `json:"attributes,omitempty"`
	IsOriginalTitle bool     `json:"isOriginalTitle,omitempty"`
}

// Name is the record returned by `get name` and GET /names/{nm}.
type Name struct {
	ID          string     `json:"id"`
	Name        string     `json:"name,omitempty"`
	BirthYear   int        `json:"birthYear,omitempty"`
	DeathYear   int        `json:"deathYear,omitempty"`
	Professions []string   `json:"professions,omitempty"`
	KnownFor    []TitleRef `json:"knownFor,omitempty"`
}

// TitleRef is a short title reference.
type TitleRef struct {
	ID           string `json:"id"`
	Kind         string `json:"kind,omitempty"`
	PrimaryTitle string `json:"primaryTitle,omitempty"`
	StartYear    int    `json:"startYear,omitempty"`
}

// TitleHit is one title search result.
type TitleHit struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind,omitempty"`
	PrimaryTitle  string   `json:"primaryTitle,omitempty"`
	OriginalTitle string   `json:"originalTitle,omitempty"`
	StartYear     int      `json:"startYear,omitempty"`
	EndYear       int      `json:"endYear,omitempty"`
	Rating        *float64 `json:"rating,omitempty"`
	Votes         int64    `json:"votes,omitempty"`
	ExactMatch    bool     `json:"exactMatch,omitempty"`
}

// NameHit is one name search result.
type NameHit struct {
	ID          string   `json:"id"`
	Name        string   `json:"name,omitempty"`
	BirthYear   int      `json:"birthYear,omitempty"`
	DeathYear   int      `json:"deathYear,omitempty"`
	Professions []string `json:"professions,omitempty"`
	KnownFor    []string `json:"knownFor,omitempty"`
	ExactMatch  bool     `json:"exactMatch,omitempty"`
}

// Health describes the loaded dataset.
type Health struct {
	Status     string           `json:"status"`
	ImportedAt string           `json:"importedAt,omitempty"`
	Files      map[string]int64 `json:"files"`
	License    string           `json:"license"`
}

// TitleQuery is a title search.
type TitleQuery struct {
	Q     string
	Kind  string
	Year  int
	Limit int
}
