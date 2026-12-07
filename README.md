# cinego

Look up and search IMDb movies, shows and people from your own machine, using
one program with nothing else to install.

cinego works in two ways:

- **Offline:** download IMDb's free dataset files once, load them into a local
  database, then search and look up titles from the command line or a small web
  API. Refresh it daily with one command.
- **Live:** ask IMDb directly for plots, posters, cast, trailers, reviews and
  more. Nothing needs to be downloaded first.

> **Data licence.** IMDb data is for personal and non-commercial use only,
> under [IMDb's terms](https://developer.imdb.com/non-commercial-datasets/).
> cinego grants no rights to the data.

## Install

Download a ready-made binary for Linux or macOS from the
[releases page](https://github.com/mhosseinab/cinego/releases), or install with
Go 1.26:

```bash
go install github.com/mhosseinab/cinego/cmd/cinego@latest
```

Check it works:

```bash
cinego -v
```

## Quick start: offline

Download the IMDb files and build the database (about 22 minutes, needs about
35 GB of free disk):

```bash
cinego refresh --dir ./data --db imdb.db
```

Look up a title or a person by IMDb id:

```bash
cinego get title tt0133093
```

```bash
cinego get name nm0000206
```

Search:

```bash
cinego search title "the matrix" --kind movie --year 1999
```

```bash
cinego search name "keanu reeves"
```

Search ignores case and accents (`les miserables` finds *Les Misérables*),
matches the start of the last word you type, and also covers translated titles.

## Quick start: live

No download needed:

```bash
cinego live search_for_title --query Interstellar
```

```bash
cinego live get_title --id tt0111161 --format normalized
```

```bash
cinego live operations
```

The last command lists everything you can ask for (54 lookups). Results are
JSON. The live lookups use IMDb's unofficial mobile app API, so IMDb can change
or block them at any time. Details: [live API guide](docs/live-imdb.md).

## Web API

### Offline data

```bash
cinego serve --db imdb.db --addr 127.0.0.1:8080
```

| Address | What you get |
| --- | --- |
| `GET /titles/tt0133093` | A title with its rating, votes, cast, crew and translated titles |
| `GET /names/nm0000206` | A person and the titles they're known for |
| `GET /search/titles?q=matrix&kind=movie&year=1999&limit=5` | Matching titles, exact matches first, then most voted |
| `GET /search/names?q=keanu&limit=5` | Matching people |
| `GET /healthz` | When the data was last loaded, and row counts |

```bash
curl -s localhost:8080/titles/tt0133093
```

```json
{"id":"tt0133093","kind":"movie","primaryTitle":"The Matrix","startYear":1999,
 "runtimeMinutes":136,"genres":["Action","Sci-Fi"],"rating":8.7,"votes":2100000, …}
```

Fields with no value are left out. Unknown ids return 404, and malformed ones 400.
The server only reads the database. While it runs, a `refresh` can replace the
database and the server switches to the new one without a restart.

### Live data

```bash
cinego live serve --addr 127.0.0.1:8081
```

```bash
curl -s localhost:8081/v1/execute -H 'Content-Type: application/json' \
  -d '{"operation":"search_for_title","query":"Interstellar"}'
```

To make it reachable from other machines, set a password in
`CINEGO_IMDB_API_TOKEN` and send it as `Authorization: Bearer <token>`. Put it
behind HTTPS.

## Keep the data fresh

IMDb publishes new files every day. Run `refresh` from cron:

```cron
17 4 * * * /usr/local/bin/cinego refresh --dir /var/lib/imdb/files --db /var/lib/imdb/imdb.db >> /var/log/cinego.log 2>&1
```

- Files that haven't changed are not downloaded again, and an interrupted
  download picks up where it stopped.
- If nothing changed, `refresh` finishes in seconds.
- A running `serve` keeps answering from the old database until the new one is
  ready, so there is no downtime.

## n8n

To use cinego in n8n automations:

- **Self-hosted n8n:** install the CineGo IMDb node. See [n8n/README.md](n8n/README.md).
- **n8n Cloud:** run `cinego live serve` somewhere reachable and call it with
  the built-in HTTP Request node.
- **Offline data:** call `cinego serve` with the HTTP Request node, e.g.
  `GET http://cinego:8080/titles/{{$json.imdbId}}`.

## Docker

```bash
docker build -t cinego .
```

```bash
docker run --rm -v imdb:/data cinego refresh
```

```bash
docker run --rm -v imdb:/data -p 8080:8080 cinego
```

## Options

| Option | Default | What it does |
| --- | --- | --- |
| `--db` | `imdb.db` (or `$CINEGO_DB`) | Database file |
| `--dir` | `data` (or `$CINEGO_DIR`) | Where downloaded files go |
| `--only` | all | Only some files, e.g. `ratings,basics` (`download`, `import`) |
| `--force` | off | Rebuild even if nothing changed (`refresh`) |
| `--sqlite-cache` | 256 | Database memory in MiB during `import`/`refresh` |
| `--memory-limit` | none | Soft cap for cinego's own memory, e.g. `1GiB` |
| `--log-format` | `text` | `text` or `json` |
| `--log-level` | `info` | `debug`, `info`, `warn` or `error` |

`--sqlite-cache` and `--memory-limit` are separate budgets, so add them together.
On a small server, try `--sqlite-cache 128 --memory-limit 1GiB`. A smaller
cache uses less memory but makes the import a bit slower.

The `download` and `import` steps can also be run separately. Run
`cinego <command> --help` for details.

## Performance

Measured on 2026-12-05 with the full IMDb data on a 4-CPU, 15 GB RAM Linux
machine with an SSD:

| | |
| --- | --- |
| Full refresh | about 22 minutes (download ~15 s, import 21.5 min) |
| Rows loaded | 218 million from 7 files |
| Database size | 16.3 GB |
| Title lookup | ~9 ms over HTTP, ~25 ms from the command line |
| Binary size | about 14 MB |

Many non-Latin titles are stored by IMDb in Latin letters (*A Separation* is
`Jodaeiye Nader az Simin`). A title can be found in Persian or Arabic script
only if IMDb lists a translated title in that script.

## Contributing

```bash
make check
```

This builds the code and runs the tests, the linters and a vulnerability scan.
The tests use small sample files and need no network.

To make a release, push a version tag on `main`, e.g. `v0.2.0`. CI runs every
check, then builds and publishes the binaries:

```bash
git tag -a v0.2.0 -m "cinego v0.2.0"
```

```bash
git push origin v0.2.0
```

## Licence

cinego's own code is MIT. The live IMDb client, adapted from IMDbPie, stays
under Apache-2.0. See [PROVENANCE.md](PROVENANCE.md) and
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
