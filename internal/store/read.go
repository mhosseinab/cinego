package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mhosseinab/cinego/internal/normalize"
	"github.com/mhosseinab/cinego/internal/tsv"
)

// ErrNotFound is returned for an unknown id.
var ErrNotFound = errors.New("not found")

// DB is a read-only view of one database file.
type DB struct {
	db *sql.DB
}

// OpenReadOnly opens path read-only. The file is treated as immutable: imdbgo
// never modifies a published database in place, it replaces it by rename.
func OpenReadOnly(path string) (*DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &DB{db: db}, nil
}

// Close closes the database.
func (d *DB) Close() error { return d.db.Close() }

func split(s sql.NullString) []string {
	if !s.Valid || s.String == "" {
		return nil
	}
	return strings.Split(s.String, ",")
}

func characters(s sql.NullString) []string {
	if !s.Valid || s.String == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(s.String), &out); err == nil {
		return out
	}
	return []string{s.String}
}

func ptrFloat(f sql.NullFloat64) *float64 {
	if !f.Valid {
		return nil
	}
	v := f.Float64
	return &v
}

func ptrInt(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// GetTitle returns the full record for a tconst such as "tt0133093".
func (d *DB) GetTitle(ctx context.Context, tconst string) (*Title, error) {
	id, ok := tsv.ID(tconst, "tt")
	if !ok {
		return nil, ErrNotFound
	}
	t := &Title{ID: FormatID("tt", id)}
	var kind, pt, ot, genres sql.NullString
	var adult, sy, ey, rt, votes sql.NullInt64
	var rating sql.NullFloat64
	err := d.db.QueryRowContext(ctx, `
		SELECT t.kind, t.primary_title, t.original_title, t.is_adult, t.start_year, t.end_year,
		       t.runtime, t.genres, r.rating, r.votes
		FROM titles t LEFT JOIN ratings r ON r.title_id = t.id WHERE t.id = ?`, id).
		Scan(&kind, &pt, &ot, &adult, &sy, &ey, &rt, &genres, &rating, &votes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	t.Kind, t.PrimaryTitle, t.OriginalTitle = kind.String, pt.String, ot.String
	t.IsAdult = adult.Int64 == 1
	t.StartYear, t.EndYear, t.RuntimeMinutes = int(sy.Int64), int(ey.Int64), int(rt.Int64)
	t.Genres = split(genres)
	t.Rating, t.Votes = ptrFloat(rating), votes.Int64

	var parent int64
	var season, episode sql.NullInt64
	err = d.db.QueryRowContext(ctx, "SELECT parent_id, season, episode FROM episodes WHERE id = ?", id).Scan(&parent, &season, &episode)
	switch {
	case err == nil:
		t.EpisodeOf = &EpisodeOf{SeriesID: FormatID("tt", parent), Season: ptrInt(season), Episode: ptrInt(episode)}
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}
	if err := d.db.QueryRowContext(ctx, "SELECT count(*) FROM episodes WHERE parent_id = ?", id).Scan(&t.EpisodeCount); err != nil {
		return nil, err
	}

	rows, err := d.db.QueryContext(ctx, `
		SELECT c.role, c.person_id, n.name FROM crew c LEFT JOIN names n ON n.id = c.person_id
		WHERE c.title_id = ? ORDER BY c.role, c.ordering`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var role string
		var pid int64
		var name sql.NullString
		if err := rows.Scan(&role, &pid, &name); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ref := PersonRef{ID: FormatID("nm", pid), Name: name.String}
		if role == "director" {
			t.Directors = append(t.Directors, ref)
		} else {
			t.Writers = append(t.Writers, ref)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = d.db.QueryContext(ctx, `
		SELECT p.person_id, n.name, p.category, p.job, p.characters
		FROM principals p LEFT JOIN names n ON n.id = p.person_id
		WHERE p.title_id = ? ORDER BY p.ordering`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var pid int64
		var name, cat, job, chars sql.NullString
		if err := rows.Scan(&pid, &name, &cat, &job, &chars); err != nil {
			_ = rows.Close()
			return nil, err
		}
		t.Principals = append(t.Principals, Principal{ID: FormatID("nm", pid), Name: name.String,
			Category: cat.String, Job: job.String, Characters: characters(chars)})
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = d.db.QueryContext(ctx, `
		SELECT title, region, language, types, attributes, is_original
		FROM akas WHERE title_id = ? ORDER BY ordering`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var title, region, lang, types, attrs sql.NullString
		var orig sql.NullInt64
		if err := rows.Scan(&title, &region, &lang, &types, &attrs, &orig); err != nil {
			_ = rows.Close()
			return nil, err
		}
		t.AlternateTitles = append(t.AlternateTitles, AltTitle{Title: title.String, Region: region.String,
			Language: lang.String, Types: split(types), Attributes: split(attrs), IsOriginalTitle: orig.Int64 == 1})
	}
	return t, closeRows(rows)
}

func closeRows(rows *sql.Rows) error {
	return errors.Join(rows.Err(), rows.Close())
}

// GetName returns the record for an nconst such as "nm0000206".
func (d *DB) GetName(ctx context.Context, nconst string) (*Name, error) {
	id, ok := tsv.ID(nconst, "nm")
	if !ok {
		return nil, ErrNotFound
	}
	n := &Name{ID: FormatID("nm", id)}
	var name, prof sql.NullString
	var by, dy sql.NullInt64
	err := d.db.QueryRowContext(ctx, "SELECT name, birth_year, death_year, professions FROM names WHERE id = ?", id).
		Scan(&name, &by, &dy, &prof)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	n.Name, n.BirthYear, n.DeathYear, n.Professions = name.String, int(by.Int64), int(dy.Int64), split(prof)
	rows, err := d.db.QueryContext(ctx, `
		SELECT k.title_id, t.kind, t.primary_title, t.start_year
		FROM known_for k LEFT JOIN titles t ON t.id = k.title_id
		WHERE k.name_id = ? ORDER BY k.ordering`, id)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tid int64
		var kind, pt sql.NullString
		var sy sql.NullInt64
		if err := rows.Scan(&tid, &kind, &pt, &sy); err != nil {
			_ = rows.Close()
			return nil, err
		}
		n.KnownFor = append(n.KnownFor, TitleRef{ID: FormatID("tt", tid), Kind: kind.String, PrimaryTitle: pt.String, StartYear: int(sy.Int64)})
	}
	return n, closeRows(rows)
}

// ftsQuery turns free text into an FTS5 query: every folded word must match,
// the last one as a prefix. It returns "" when nothing searchable remains.
func ftsQuery(q string) (match, folded string) {
	toks := normalize.Tokens(q)
	if len(toks) == 0 {
		return "", ""
	}
	parts := make([]string, len(toks))
	for i, t := range toks {
		parts[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"`
	}
	parts[len(parts)-1] += "*"
	return strings.Join(parts, " "), strings.Join(toks, " ")
}

func clampLimit(n int) int {
	switch {
	case n <= 0:
		return 10
	case n > 100:
		return 100
	}
	return n
}

// SearchTitles matches primary, original and alternate titles. Results are
// ranked by exact (folded) match first, then by number of votes.
func (d *DB) SearchTitles(ctx context.Context, q TitleQuery) ([]TitleHit, error) {
	match, folded := ftsQuery(q.Q)
	if match == "" {
		return []TitleHit{}, nil
	}
	rows, err := d.db.QueryContext(ctx, `
		WITH m AS (
			SELECT title_id AS id, max(text = ?1) AS exact FROM title_search
			WHERE title_search MATCH ?2 GROUP BY title_id)
		SELECT t.id, t.kind, t.primary_title, t.original_title, t.start_year, t.end_year, r.rating, r.votes, m.exact
		FROM m JOIN titles t ON t.id = m.id LEFT JOIN ratings r ON r.title_id = t.id
		WHERE (?3 = '' OR t.kind = ?3) AND (?4 = 0 OR t.start_year = ?4)
		ORDER BY m.exact DESC, coalesce(r.votes, 0) DESC, t.id
		LIMIT ?5`, folded, match, q.Kind, q.Year, clampLimit(q.Limit))
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	out := []TitleHit{}
	for rows.Next() {
		var id int64
		var kind, pt, ot sql.NullString
		var sy, ey, votes sql.NullInt64
		var rating sql.NullFloat64
		var exact bool
		if err := rows.Scan(&id, &kind, &pt, &ot, &sy, &ey, &rating, &votes, &exact); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, TitleHit{ID: FormatID("tt", id), Kind: kind.String, PrimaryTitle: pt.String,
			OriginalTitle: ot.String, StartYear: int(sy.Int64), EndYear: int(ey.Int64),
			Rating: ptrFloat(rating), Votes: votes.Int64, ExactMatch: exact})
	}
	return out, closeRows(rows)
}

// SearchNames matches primary names, ranked by exact match then by the total
// votes of the titles the person is known for.
func (d *DB) SearchNames(ctx context.Context, q string, limit int) ([]NameHit, error) {
	match, folded := ftsQuery(q)
	if match == "" {
		return []NameHit{}, nil
	}
	rows, err := d.db.QueryContext(ctx, `
		WITH m AS (
			SELECT name_id AS id, max(text = ?1) AS exact FROM name_search
			WHERE name_search MATCH ?2 GROUP BY name_id)
		SELECT n.id, n.name, n.birth_year, n.death_year, n.professions, m.exact,
		       (SELECT group_concat(title_id, ',') FROM (SELECT title_id FROM known_for k WHERE k.name_id = n.id ORDER BY ordering))
		FROM m JOIN names n ON n.id = m.id
		ORDER BY m.exact DESC, coalesce(n.popularity, 0) DESC, n.id
		LIMIT ?3`, folded, match, clampLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}
	out := []NameHit{}
	for rows.Next() {
		var id int64
		var name, prof, known sql.NullString
		var by, dy sql.NullInt64
		var exact bool
		if err := rows.Scan(&id, &name, &by, &dy, &prof, &exact, &known); err != nil {
			_ = rows.Close()
			return nil, err
		}
		h := NameHit{ID: FormatID("nm", id), Name: name.String, BirthYear: int(by.Int64), DeathYear: int(dy.Int64),
			Professions: split(prof), ExactMatch: exact}
		for _, k := range split(known) {
			if n, ok := tsv.ID("tt"+k, "tt"); ok {
				h.KnownFor = append(h.KnownFor, FormatID("tt", n))
			}
		}
		out = append(out, h)
	}
	return out, closeRows(rows)
}

// Health reports import time and per-file row counts.
func (d *DB) Health(ctx context.Context) (*Health, error) {
	h := &Health{Status: "ok", Files: map[string]int64{}, License: License}
	if err := d.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'imported_at'").Scan(&h.ImportedAt); err != nil {
		return nil, err
	}
	rows, err := d.db.QueryContext(ctx, "SELECT file, rows FROM file_counts ORDER BY file")
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f string
		var n int64
		if err := rows.Scan(&f, &n); err != nil {
			_ = rows.Close()
			return nil, err
		}
		h.Files[f] = n
	}
	return h, closeRows(rows)
}
