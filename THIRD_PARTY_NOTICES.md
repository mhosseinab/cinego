# Third-party notices

## IMDbPie-derived component

- Upstream: [richardARPANET/imdb-pie](https://github.com/richardARPANET/imdb-pie)
- Version: **5.8.1**
- Source commit: `ff9f852999f4e1ea896103df289e6ead9e9823e3`
- Copyright **2017 Richard O'Dwyer**
- Licence: **Apache License 2.0**; complete text in [imdbpie/LICENSE](imdbpie/LICENSE).
- Notice: [imdbpie/NOTICE](imdbpie/NOTICE).

The Go package in `imdbpie/` translates and modifies the original Python client,
authentication and facade. `internal/liveapi/`, `cmd/cinego/live.go` and `n8n/`
adapt the earlier Go JSON executable and n8n wrapper. These components retain
Apache-2.0. Modifications include native Go models, explicit errors, bounded
caches and requests, process-safe credential persistence, a JSON protocol, the
CineGo command integration and a private n8n node. Compatibility differences are
documented in [docs/live-imdb.md](docs/live-imdb.md).

The original dataset implementation and unrelated CineGo files remain under the
repository's MIT licence. The root MIT licence does not replace Apache-2.0 for
the components above. The npm node package also includes its own complete
Apache-2.0 `LICENSE` and `NOTICE`.

## Other dependencies

Go dependencies and versions remain recorded in `go.mod` and `go.sum`. The
imported IMDbPie package adds no third-party Go dependencies. n8n development
dependencies and their versions are recorded in `n8n/package-lock.json`; the
installed adapter uses n8n's own `n8n-workflow` runtime and Node.js built-ins.

## Data and trademarks

Source-code licences do not grant rights to IMDb data. CineGo is not affiliated
with or endorsed by IMDb or n8n. IMDb's downloadable datasets and the unofficial
mobile service are separate data sources with their own terms and availability.
