# cinego

One static Go binary that downloads IMDb's non-commercial datasets, imports
them into a local SQLite database, and looks up and searches titles and people,
from the command line or a read-only HTTP API. The same binary also provides
live IMDb metadata through the optional `live` commands and a private n8n node.

> **Data licence.** IMDb data is for personal and non-commercial use only,
> under IMDb's terms (https://developer.imdb.com/non-commercial-datasets/).
> cinego grants no rights to the data. The same notice is printed by
> `cinego --help` and returned by `GET /healthz`.

The original CineGo code is MIT-licensed. The imported IMDbPie client and adapted
live/n8n integration retain Apache-2.0. See [PROVENANCE.md](PROVENANCE.md) and
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md). No cinemagoer source was used.

## Install

From source (Go 1.26, no C compiler needed, `CGO_ENABLED=0`):

```bash
go install github.com/mhosseinab/cinego/cmd/cinego@latest
```

Or build release binaries for linux/amd64, linux/arm64 and darwin/arm64 into `dist/`:

```bash
make dist
```

Or the container image (`FROM scratch`, CA certificates included):

```bash
docker build -t cinego .
```

```bash
docker run --rm -v imdb:/data cinego refresh
```

```bash
docker run --rm -v imdb:/data -p 8080:8080 cinego
```

## Commands

Global flags: `--db URI` (default `sqlite://imdb.db`, env `CINEGO_DB`),
`--log-format text|json`, `--log-level debug|info|warn|error`,
`--memory-limit SIZE` (see [Memory](#memory)).
`--dir` defaults to `data` (env `CINEGO_DIR`).

Database URIs: `sqlite:///abs/path.db`, `sqlite://relative.db` or a bare path.
`postgres://…` is reserved for a future Postgres backend and is rejected by
this build.

`--only` takes a comma-separated list of `basics,akas,ratings,episode,crew,principals,names`
(full names such as `title.ratings` also work).

### download

```bash
cinego download --dir ./data [--only ratings,basics]
```

Each file is written to `NAME.part` and renamed once complete. ETag and
Last-Modified are kept in `NAME.meta.json`; on the next run an unchanged file
is skipped (`304 Not Modified`), and an interrupted download resumes with a
`Range` request if the server still has the same version.

### import

```bash
cinego import --dir ./data --db sqlite:///var/lib/imdb/imdb.db [--only ratings]
```

Streams each `.tsv.gz` (nothing is loaded whole into memory), inserts in
batched transactions, builds indexes and the search index after the load, then
renames the new file over the old one. Readers never see a half-loaded
database. With `--only`, the other datasets are copied from the existing
database. Prints the row count for each file.

### get

```bash
cinego get title tt0133093 [--format json|text]
```

```bash
cinego get name nm0000206 --format json
```

### search

```bash
cinego search title "the matrix" --kind movie --year 1999 --limit 5
```

```bash
cinego search name "keanu reeves" --limit 5
```

Search covers primary, original and alternate titles, is case- and
diacritic-insensitive (`les miserables` finds *Les Misérables*; Arabic
harakat and Arabic/Persian letter variants such as `ي`/`ی` and `ك`/`ک` are
folded), treats the last word as a prefix, and ranks exact matches first, then
by number of votes.

### refresh

```bash
cinego refresh --dir ./data --db sqlite:///var/lib/imdb/imdb.db [--force]
```

Download, then import and swap. If no file changed and the database exists,
the import is skipped.

### Memory

An import uses memory in two places:

- **SQLite's page cache**, set with `--sqlite-cache MiB` on `import` and
  `refresh` (default 256). It is C-side memory, so Go's limit does not cover it.
- **Go's heap**: the parser, batches and the HTTP server. Cap it with
  `--memory-limit` (e.g. `1GiB`, `1536MiB`), which works like `GOMEMLIMIT`. It
  is a soft limit: Go collects garbage more often as the heap nears it.

Budget the two together. On a small server, for example:

```bash
cinego refresh --dir ./data --db sqlite://imdb.db --sqlite-cache 128 --memory-limit 1GiB
```

A smaller cache keeps memory down; it may make the index and search-index
steps slower. `serve` uses SQLite's small default cache per connection.

### serve

```bash
cinego serve --db sqlite:///var/lib/imdb/imdb.db --addr 127.0.0.1:8080
```

Read-only: the database is opened with `mode=ro&immutable=1` and
`query_only`. When `refresh` swaps in a new file, the server notices on the
next request and switches over; requests in flight finish on the old file.
SIGINT/SIGTERM shut it down gracefully.

### live: IMDb metadata without a dataset import

The live client is built into the same `cinego` executable. It uses the
unofficial mobile API from IMDbPie 5.8.1; no Python, extra executable or local
SQLite database is needed for these commands.

```bash
cinego live search_for_title --query Interstellar
cinego live get_title --id tt0111161 --format normalized
cinego live get_name --id nm0000209 --format normalized
cinego live operations
```

It includes all 52 original public client operations, two cache utilities and
13 normalized facade operations. Examples include plots, posters, ratings,
cast/crew, trailers, episodes, awards, watch options and person biographies.
Each endpoint remains subject to IMDb's availability.

For automation, send one JSON object on stdin:

```bash
cinego live run <<'JSON'
{"operation":"get_title","id":"tt0111161","format":"normalized","timeout_seconds":30}
JSON
```

Live results use an `{"ok":true,"operation":"…","data":…}` envelope and the
original IMDbPie snake_case fields. The existing dataset commands and their
camelCase HTTP responses retain their current behavior. Live lookups do not
write into the dataset database or run automatically on dataset misses.

Run the live HTTP service, independently of a dataset database:

```bash
cinego live serve --addr 127.0.0.1:8081
```

It exposes `POST /v1/execute` with the same JSON request and response. For a
non-loopback listener, set `CINEGO_IMDB_API_TOKEN` and send it as a bearer token.
See [the live API guide](docs/live-imdb.md) for configuration, errors, Go usage,
source compatibility and [the operation list](docs/live-imdb-operations.md).

### n8n

The private **CineGo IMDb** node calls `cinego live run` using JSON stdin, then
returns the result as ordinary n8n items. It supports all live operations,
normalized output, item linking, cancellation and Continue On Fail. It does not
require enabling n8n's Execute Command node.

```bash
make n8n-build
docker build -f deploy/n8n/Dockerfile -t n8n-cinego .
```

The Dockerfile builds CineGo and the node from source, then copies their outputs
into n8n. Set your existing deployment to the resulting image while preserving
its database, volumes and environment. The default n8n base is 2.50.7; override
`N8N_IMAGE` to match another deployment version and test it before upgrading.

Add **CineGo IMDb**, select **Normalized / Get Title**, and set **IMDb ID** to
`{{ $json.imdb_id }}`. Object results are returned directly in `$json`.

For a non-Docker setup, install the one CineGo binary, set `CINEGO_BINARY` to its
absolute path and load the compiled node directory. See [n8n/README.md](n8n/README.md)
for installation and [example workflows](n8n/examples/). In n8n Cloud, use the
built-in HTTP Request node against a hosted live HTTP service instead.

## HTTP API

All responses are JSON. Field names are camelCase and stable. Ratings are
numbers from 0 to 10, votes are integers, and absent values are omitted (never
`""` or `0`). Errors are `{"error": "..."}`.

| Route | Status codes |
| --- | --- |
| `GET /titles/{tt}` | 200; 400 if the id doesn't match `^tt\d{7,10}$`; 404 if unknown |
| `GET /names/{nm}` | 200; 400 if the id doesn't match `^nm\d{7,10}$`; 404 if unknown |
| `GET /search/titles?q=&kind=&year=&limit=` | 200; 400 if `q` is missing or `year`/`limit` (1–100) is invalid |
| `GET /search/names?q=&limit=` | 200; 400 as above |
| `GET /healthz` | 200 with import time, per-file row counts and the licence notice |

```bash
curl -s localhost:8080/titles/tt0133093
```

```json
{
  "id": "tt0133093",
  "kind": "movie",
  "primaryTitle": "The Matrix",
  "originalTitle": "The Matrix",
  "startYear": 1999,
  "runtimeMinutes": 136,
  "genres": ["Action", "Sci-Fi"],
  "rating": 8.7,
  "votes": 2100000,
  "directors": [{"id": "nm0905154", "name": "Lana Wachowski"}, {"id": "nm0905152", "name": "Lilly Wachowski"}],
  "writers": [{"id": "nm0905152", "name": "Lilly Wachowski"}, {"id": "nm0905154", "name": "Lana Wachowski"}],
  "principals": [
    {"id": "nm0000206", "name": "Keanu Reeves", "category": "actor", "characters": ["Neo"]},
    {"id": "nm0905152", "name": "Lilly Wachowski", "category": "writer", "job": "written by"}
  ],
  "alternateTitles": [
    {"title": "Матрица", "region": "RU", "types": ["imdbDisplay"]},
    {"title": "ماتریکس", "region": "IR", "language": "fa", "types": ["imdbDisplay"]},
    {"title": "The Matrix", "types": ["original"], "isOriginalTitle": true}
  ]
}
```

(Shortened; values here are from the test fixtures.) Episodes also carry
`"episodeOf": {"seriesId": "tt…", "season": 1, "episode": 2}` and series carry
`"episodeCount"`.

```bash
curl -s 'localhost:8080/search/titles?q=the+matrix&kind=movie&year=1999&limit=1'
```

```json
{"results": [{"id": "tt0133093", "kind": "movie", "primaryTitle": "The Matrix", "originalTitle": "The Matrix", "startYear": 1999, "rating": 8.7, "votes": 2100000, "exactMatch": true}]}
```

```bash
curl -s localhost:8080/healthz
```

```json
{"status": "ok", "importedAt": "2026-12-05T15:39:29Z", "files": {"name.basics": 9, "title.akas": 9, "title.basics": 11, "title.crew": 4, "title.episode": 3, "title.principals": 7, "title.ratings": 8}, "license": "IMDb data is for personal and non-commercial use only, ..."}
```

For an n8n HTTP Request node: `GET http://cinego:8080/titles/{{$json.imdbId}}`
and read `rating`, `votes`, `primaryTitle`, `startYear`, `runtimeMinutes`,
`genres`. A 404 means the id is not in the dataset (e.g. too new).

## Cron

IMDb refreshes the files daily. A crontab entry that refreshes at 04:17 and
logs as JSON:

```cron
17 4 * * * /usr/local/bin/cinego refresh --dir /var/lib/imdb/files --db sqlite:///var/lib/imdb/imdb.db --log-format json >> /var/log/cinego.log 2>&1
```

A running `cinego serve` on the same database path picks up the new file
without a restart. Keep enough free disk for two databases plus the downloaded
files during a refresh.

## Full-dataset numbers

Measured by hand on 2026-12-05 against the real datasets (4 vCPU, 15 GB RAM,
SSD, Linux amd64, cinego built from `main`).

### How long it takes

`refresh` takes about **22 minutes**: the download takes about 15 s on a fast
link, and the import **21 min 34 s**. Each daily run is a full rebuild, because
IMDb republishes every file each day. A running `serve` keeps answering from the
old database until the new one is swapped in, so there is no downtime. If no
file changed since the last run, `refresh` skips the import and finishes in
seconds. During a refresh, keep about 35 GB free: the downloaded files plus the
old and new database side by side.

### Where the import time goes

| Step | Time | Notes |
| --- | --- | --- |
| Load the 7 files | 12 min 59 s | 218M rows; search text is folded and staged while loading |
| Build indexes | 1 min 46 s | |
| Name popularity | 59 s | votes of each person's known-for titles |
| Search index | 9 min 1 s | 40M distinct folded titles into SQLite FTS5 |
| ANALYZE | 7 s | sampled |

### Size and speed

| | |
| --- | --- |
| Rows | principals 103.2M, akas 60.8M, names 15.9M, basics 13.0M, crew 13.0M, episode 10.1M, ratings 1.7M |
| Database | 16.3 GB |
| Binary | 13.9 MB linux/amd64 (13.2 MB linux/arm64, 13.3 MB darwin/arm64), static, stripped |
| `get title tt0133093` | ~25 ms for the whole CLI process; ~9 ms over HTTP |

Note: IMDb often stores non-Latin original titles in transliteration (for
example *A Separation* is `Jodaeiye Nader az Simin`). Search finds a Persian
or Arabic-script title only when IMDb has an alternate title in that script
(about 3,100 rows of `title.akas` today).

## Development

```bash
make check
```

runs build, `go vet`, `golangci-lint`, `go test -race` and `govulncheck`.
Tests use the small fixtures in `testdata/fixtures` and never touch the
network by default (HTTP clients are tested against `httptest`). Regenerate golden JSON
with `go test ./internal/store -update`.

The imported live client has separate opt-in real-network tests:

```bash
CINEGO_IMDB_LIVE=1 go test -run TestLive -v ./imdbpie
```

The n8n adapter needs Node.js 24+ and npm for development. `make n8n-test` installs
its pinned development dependencies, builds it, runs its tests, and checks its
operation list and subprocess protocol against the compiled CineGo executable.
The Go-only commands and static binary do not require Node.js.

## Releasing

Releases are built by CI (`.github/workflows/release.yml`). Pushing a `v*`
tag that is on `main` first runs the full CI workflow (`ci.yml`, called as a
reusable workflow) on the tagged commit; only if it passes does the release job
build linux/amd64, linux/arm64 and
darwin/arm64, pack each binary with the README, source licences, third-party
notices, live API guide and n8n installation files, build a separate installable
`n8n-nodes-cinego` package, write `SHA256SUMS` and publish the GitHub release. The
reusable CI check also tests the n8n adapter. Notes come from
`docs/release-notes/<tag>.md` if it exists; otherwise GitHub generates them.

```bash
git checkout main && git pull && git tag -a v0.1.0 -m "cinego v0.1.0" && git push origin v0.1.0
```
