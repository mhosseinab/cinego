# Provenance

imdbgo is a clean-room implementation. No source code from cinemagoer (GPL-2.0)
was read, copied, translated or paraphrased.

## Sources used

| Source | Used for |
| --- | --- |
| cinemagoer's README and CLI help (https://github.com/cinemagoer/cinemagoer, release 2026.11.29) | Only as a list of features to offer: download the datasets, import them into a local database, look up and search titles and people. |
| IMDb's dataset description, https://developer.imdb.com/non-commercial-datasets/ | File names, column names and meanings, `\N` for missing values, comma-separated array fields, and the licence terms. The implementation follows this page. |
| The dataset files themselves, https://datasets.imdbws.com/ | Checking the real format. One finding: `title.akas` separates the values of `attributes` with the byte `0x02`, not a comma, so imdbgo accepts both. |
| Go standard library, `modernc.org/sqlite`, `golang.org/x/text`, `github.com/spf13/cobra` documentation | Implementation. |
| SQLite FTS5 documentation (https://sqlite.org/fts5.html) | Full-text search and the `unicode61 remove_diacritics 2` tokenizer. |

## Not used

- cinemagoer's source code, tests, database schema or SQL.
- Any other IMDb client library.

## How it was built

Tests and fixtures were written first from IMDb's file descriptions:
`testdata/fixtures/*.tsv.gz` are hand-written, tiny files (made-up
episode ids, real-looking titles) that cover `\N`, list fields, a series with
episodes, and Persian, Arabic and French titles. The code was then written to
pass those tests and was finally checked against the full real datasets.

The code was written with the help of an AI coding assistant (Claude Code),
working from the sources above only.

## Licence

The imdbgo source code is MIT-licensed (see `LICENSE`). IMDb's data is not
covered by that licence: it is for personal and non-commercial use only, under
IMDb's terms. imdbgo grants no rights to the data.
