// Copyright 2026 IMDbPie Go contributors.
// Derived from IMDbPie by Richard O'Dwyer, licensed under Apache-2.0.

package imdbpie

// Image is an IMDb image. Unknown dimensions are JSON null.
type Image struct {
	URL    *string `json:"url"`
	Width  *int    `json:"width"`
	Height *int    `json:"height"`
}

// TitleVideo contains the first available trailer playback URL.
type TitleVideo struct {
	ContentType     *string `json:"content_type"`
	Description     *string `json:"description"`
	URL             *string `json:"url"`
	DurationSeconds *int    `json:"duration_seconds"`
}

// TitleName is a person credited in a title.
type TitleName struct {
	Name       *string  `json:"name"`
	Category   *string  `json:"category"`
	IMDbID     *string  `json:"imdb_id"`
	Job        *string  `json:"job"`
	Characters []string `json:"characters"`
}

// TitleRelease preserves partial dates such as "2026" or "2026-07" verbatim.
// Complete dates and RFC3339 timestamps are normalized to YYYY-MM-DD.
type TitleRelease struct {
	Date   *string `json:"date"`
	Region *string `json:"region"`
}

// Title corresponds to the Python facade's Title object. Episodes contains IMDb
// IDs; callers can fetch each episode explicitly rather than triggering lazy I/O.
type Title struct {
	IMDbID               string         `json:"imdb_id"`
	Title                string         `json:"title"`
	Type                 string         `json:"type"`
	Certification        *string        `json:"certification"`
	Year                 *int           `json:"year"`
	Genres               []string       `json:"genres"`
	Writers              []TitleName    `json:"writers"`
	Creators             []TitleName    `json:"creators"`
	Credits              []TitleName    `json:"credits"`
	Directors            []TitleName    `json:"directors"`
	Stars                []TitleName    `json:"stars"`
	Image                *Image         `json:"image"`
	Episodes             []string       `json:"episodes"`
	RatingCount          int            `json:"rating_count"`
	Releases             []TitleRelease `json:"releases"`
	Season               *int           `json:"season"`
	Episode              *int           `json:"episode"`
	Rating               *float64       `json:"rating"`
	PlotOutline          *string        `json:"plot_outline"`
	ReleaseDate          *string        `json:"release_date"`
	Runtime              *int           `json:"runtime"`
	Metacritic           *int           `json:"metacritic"`
	AwardsSummary        any            `json:"awards_summary"`
	SpokenLanguages      []any          `json:"spoken_languages"`
	Countries            []any          `json:"countries"`
	AlternateTitles      []any          `json:"alternate_titles"`
	AlternateTitlesCount int            `json:"alternate_titles_count"`
	TopRank              any            `json:"top_rank"`
	Trailer              *TitleVideo    `json:"trailer"`
	ProductionStatus     any            `json:"production_status"`
	CertificateReason    *string        `json:"certificate_reason"`
}

// Name corresponds to the Python facade's Name object.
type Name struct {
	Name              string   `json:"name"`
	IMDbID            string   `json:"imdb_id"`
	Image             *Image   `json:"image"`
	BirthPlace        *string  `json:"birth_place"`
	Gender            *string  `json:"gender"`
	Bios              []string `json:"bios"`
	DateOfBirth       *string  `json:"date_of_birth"`
	Filmography       []string `json:"filmography"`
	Jobs              []any    `json:"jobs"`
	KnownFor          []string `json:"known_for"`
	RealName          *string  `json:"real_name"`
	HeightCentimeters *float64 `json:"height_centimeters"`
}

type TitleSearchResult struct {
	IMDbID string  `json:"imdb_id"`
	Title  string  `json:"title"`
	Type   *string `json:"type"`
	Year   *int    `json:"year"`
}

type NameSearchResult struct {
	IMDbID string `json:"imdb_id"`
	Name   string `json:"name"`
}

type WatchOption struct {
	Provider   *string `json:"provider"`
	Category   string  `json:"category"`
	URL        *string `json:"url"`
	ProviderID *string `json:"provider_id"`
	Notes      *string `json:"notes"`
}

// TitleBusiness preserves currency and amount objects from IMDb verbatim.
type TitleBusiness struct {
	Budget              any   `json:"budget"`
	WorldwideGross      any   `json:"worldwide_gross"`
	Gross               []any `json:"gross"`
	OpeningWeekendGross []any `json:"opening_weekend_gross"`
}

type TitleCertificate struct {
	Country     string   `json:"country"`
	Certificate *string  `json:"certificate"`
	Attributes  []string `json:"attributes"`
}

type FilmingLocation struct {
	Location   *string  `json:"location"`
	Attributes []string `json:"attributes"`
	Notes      []string `json:"notes"`
}

type Award struct {
	Name      *string  `json:"name"`
	Category  *string  `json:"category"`
	Year      *int     `json:"year"`
	Won       bool     `json:"won"`
	EventName *string  `json:"event_name"`
	TitleIDs  []string `json:"title_ids"`
}
