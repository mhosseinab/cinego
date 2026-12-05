package store

const schemaTables = `
CREATE TABLE titles (
	id INTEGER PRIMARY KEY, kind TEXT, primary_title TEXT, original_title TEXT,
	is_adult INTEGER, start_year INTEGER, end_year INTEGER, runtime INTEGER, genres TEXT);
CREATE TABLE akas (
	title_id INTEGER NOT NULL, ordering INTEGER, title TEXT, region TEXT, language TEXT,
	types TEXT, attributes TEXT, is_original INTEGER);
CREATE TABLE ratings (title_id INTEGER PRIMARY KEY, rating REAL, votes INTEGER);
CREATE TABLE episodes (id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL, season INTEGER, episode INTEGER);
CREATE TABLE crew (title_id INTEGER NOT NULL, role TEXT NOT NULL, ordering INTEGER, person_id INTEGER NOT NULL);
CREATE TABLE principals (
	title_id INTEGER NOT NULL, ordering INTEGER, person_id INTEGER NOT NULL,
	category TEXT, job TEXT, characters TEXT);
CREATE TABLE names (
	id INTEGER PRIMARY KEY, name TEXT, birth_year INTEGER, death_year INTEGER,
	professions TEXT, popularity INTEGER);
CREATE TABLE known_for (name_id INTEGER NOT NULL, ordering INTEGER, title_id INTEGER NOT NULL);
CREATE TABLE file_counts (file TEXT PRIMARY KEY, rows INTEGER NOT NULL, imported_at TEXT NOT NULL);
CREATE TABLE meta (key TEXT PRIMARY KEY, value TEXT);
`

// Built after the bulk load.
const schemaIndexes = `
CREATE INDEX akas_title ON akas(title_id);
CREATE INDEX episodes_parent ON episodes(parent_id);
CREATE INDEX crew_title ON crew(title_id);
CREATE INDEX principals_title ON principals(title_id);
CREATE INDEX known_for_name ON known_for(name_id);
`

// Created before the load: the loader writes folded search text as it streams.
// title_stage is a TEMP table (separate file, discarded on close) so it leaves
// no free pages behind in the published database.
const schemaSearchTables = `
CREATE VIRTUAL TABLE title_search USING fts5(text, title_id UNINDEXED, tokenize = 'unicode61 remove_diacritics 2');
CREATE VIRTUAL TABLE name_search USING fts5(text, name_id UNINDEXED, tokenize = 'unicode61 remove_diacritics 2');
CREATE TEMP TABLE title_stage (title_id INTEGER NOT NULL, text TEXT NOT NULL);
`

// Fallbacks for datasets copied from the previous database instead of loaded.
const (
	stageFromTitles = `INSERT INTO title_stage
	SELECT id, f FROM (SELECT id, cinego_fold(primary_title) AS f FROM titles
		UNION SELECT id, cinego_fold(original_title) FROM titles) WHERE f IS NOT NULL AND f <> ''`
	stageFromAkas = `INSERT INTO title_stage
	SELECT title_id, f FROM (SELECT DISTINCT title_id, cinego_fold(title) AS f FROM akas) WHERE f IS NOT NULL AND f <> ''`
	namesFromNames = `INSERT INTO name_search(text, name_id)
	SELECT f, id FROM (SELECT id, cinego_fold(name) AS f FROM names) WHERE f IS NOT NULL AND f <> ''`
)

// The stage holds titles already de-duplicated within each file; DISTINCT
// removes the remaining cross-file duplicates (an alternate title equal to the
// primary title) with a plain sort, no per-row function calls.
const schemaSearch = `
INSERT INTO title_search(text, title_id) SELECT DISTINCT text, title_id FROM title_stage;
DROP TABLE title_stage;
INSERT INTO title_search(title_search) VALUES ('optimize');
INSERT INTO name_search(name_search) VALUES ('optimize');
`

// A sampled ANALYZE: the planner only needs rough statistics.
const schemaAnalyze = `PRAGMA analysis_limit = 1000; ANALYZE;`

// Popularity orders name search: total votes of the titles a person is known for.
const schemaPopularity = `
UPDATE names SET popularity = (
	SELECT sum(r.votes) FROM known_for k JOIN ratings r ON r.title_id = k.title_id
	WHERE k.name_id = names.id);
`
