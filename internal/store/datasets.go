package store

import (
	"fmt"
	"strings"
)

// License is the notice printed by --help, the README and /healthz.
const License = "IMDb data is for personal and non-commercial use only, under IMDb's terms " +
	"(https://developer.imdb.com/non-commercial-datasets/). cinego grants no rights to the data."

// Dataset is one of IMDb's files.
type Dataset struct {
	Name   string   // e.g. "title.basics"
	Short  string   // e.g. "basics", accepted by --only
	Header []string // expected columns
	Tables []string // tables it fills
}

// FileName is the on-disk / remote file name.
func (d Dataset) FileName() string { return d.Name + ".tsv.gz" }

// Datasets lists the files in import order.
var Datasets = []Dataset{
	{"title.basics", "basics", []string{"tconst", "titleType", "primaryTitle", "originalTitle", "isAdult", "startYear", "endYear", "runtimeMinutes", "genres"}, []string{"titles"}},
	{"title.akas", "akas", []string{"titleId", "ordering", "title", "region", "language", "types", "attributes", "isOriginalTitle"}, []string{"akas"}},
	{"title.ratings", "ratings", []string{"tconst", "averageRating", "numVotes"}, []string{"ratings"}},
	{"title.episode", "episode", []string{"tconst", "parentTconst", "seasonNumber", "episodeNumber"}, []string{"episodes"}},
	{"title.crew", "crew", []string{"tconst", "directors", "writers"}, []string{"crew"}},
	{"title.principals", "principals", []string{"tconst", "ordering", "nconst", "category", "job", "characters"}, []string{"principals"}},
	{"name.basics", "names", []string{"nconst", "primaryName", "birthYear", "deathYear", "primaryProfession", "knownForTitles"}, []string{"names", "known_for"}},
}

// Select resolves an --only list ("ratings,basics" or full names) to datasets.
// An empty list selects all of them.
func Select(only []string) ([]Dataset, error) {
	if len(only) == 0 {
		return Datasets, nil
	}
	want := map[string]bool{}
	for _, o := range only {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		found := false
		for _, d := range Datasets {
			if o == d.Name || o == d.Short || o == d.FileName() || (o == "name" && d.Short == "names") {
				want[d.Name], found = true, true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown dataset %q (want one of %s)", o, shortNames())
		}
	}
	var out []Dataset
	for _, d := range Datasets {
		if want[d.Name] {
			out = append(out, d)
		}
	}
	return out, nil
}

func shortNames() string {
	s := make([]string, len(Datasets))
	for i, d := range Datasets {
		s[i] = d.Short
	}
	return strings.Join(s, ",")
}
