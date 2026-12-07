# Provenance

The original dataset implementation in cinego is a clean-room implementation.
No source code from cinemagoer (GPL-2.0)
was read, copied, translated or paraphrased.

The optional live IMDb client is adapted from IMDbPie under Apache-2.0. It is
separate from the original dataset implementation and is not described as
clean-room code. Both are compiled into the same cinego executable.

## Sources used

| Source | Used for |
| --- | --- |
| cinemagoer's README and CLI help (https://github.com/cinemagoer/cinemagoer, release 2026.11.29) | Only as a list of features to offer: download the datasets, import them into a local database, look up and search titles and people. |
| IMDb's dataset description, https://developer.imdb.com/non-commercial-datasets/ | File names, column names and meanings, `\N` for missing values, comma-separated array fields, and the licence terms. The implementation follows this page. |
| The dataset files themselves, https://datasets.imdbws.com/ | Checking the real format. One finding: `title.akas` separates the values of `attributes` with the byte `0x02`, not a comma, so cinego accepts both. |
| Go standard library, `modernc.org/sqlite`, `golang.org/x/text`, `github.com/spf13/cobra` documentation | Implementation. |
| SQLite FTS5 documentation (https://sqlite.org/fts5.html) | Full-text search and the `unicode61 remove_diacritics 2` tokenizer. |
| IMDbPie 5.8.1, https://github.com/richardARPANET/imdb-pie, commit `ff9f852999f4e1ea896103df289e6ead9e9823e3` | Source of the Go port in `imdbpie/`: mobile endpoints, temporary credentials, SigV4 signing, raw operations and normalized facade. Copyright 2017 Richard O'Dwyer, Apache-2.0. |
| The earlier IMDbPie Go adaptation | Adapted JSON transport in `internal/liveapi/`, the Cobra integration in `cmd/cinego/live.go`, and the private n8n node in `n8n/`. These retain Apache-2.0 notices. |
| Official n8n private-node documentation, https://docs.n8n.io/connect/create-nodes/deploy-your-node/install-private-nodes.md | Private-node installation and runtime layout. |

## Not used

- cinemagoer's source code, tests, database schema or SQL.

## How it was built

For the original dataset implementation, tests and fixtures were written first from IMDb's file descriptions:
`testdata/fixtures/*.tsv.gz` are hand-written, tiny files (made-up
episode ids, real-looking titles) that cover `\N`, list fields, a series with
episodes, and Persian, Arabic and French titles. The code was then written to
pass those tests and was finally checked against the full real datasets.

The dataset code was written with the help of an AI coding assistant (Claude Code),
working from the sources above only.

The live client was translated from the pinned IMDbPie source with the help of
ChatGPT, then integrated into CineGo. Its tests include mocked upstream responses,
an endpoint mapping checked against the pinned source, independent botocore
signature vectors, and opt-in live tests. The n8n node calls `cinego live run`;
no standalone IMDbPie executable or Python interpreter is used.

## Licence

The original CineGo code remains MIT-licensed (see `LICENSE`). IMDbPie-derived
components retain Apache-2.0; see `THIRD_PARTY_NOTICES.md`, `imdbpie/LICENSE` and
`imdbpie/NOTICE`. Release archives include these notices.

Neither source-code licence covers IMDb's data. The downloadable datasets are
for personal and non-commercial use under IMDb's terms. The live mobile API is
unofficial and controlled by IMDb. CineGo grants no rights to IMDb data.
