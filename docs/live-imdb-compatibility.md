# Live client compatibility with IMDbPie 5.8.1

Ported source: `richardARPANET/imdb-pie`, commit
`ff9f852999f4e1ea896103df289e6ead9e9823e3`.

The operation names, endpoint paths, template names, service/region used for AWS
signing, app key and user agent come from this source. The raw client preserves
the operation's result shape: resource endpoints unwrap `resource`, while
template operations return their complete JSON object. The facade uses the
original snake_case field names.

## Deliberate differences

| Area | Go behavior |
| --- | --- |
| Runtime | Native executable; no Python, requests, botocore or pickle at runtime. |
| Data objects | Typed Go models and JSON; Python attribute objects are not reproduced. |
| Episodes | Normalized `episodes` is an array of IMDb IDs, replacing Python's lazy collection. Fetch each ID explicitly if full episode data is needed. |
| Partial dates | Retain `2026` or `2026-07` as supplied. Do not invent missing month/day values. Complete dates/RFC3339 timestamps become `YYYY-MM-DD`. |
| IDs | Require `tt`/`nm` plus exactly seven or eight digits, and the correct prefix for each operation. Reject the Python validator's accidental acceptance of trailing text or other prefixes. Uppercase inputs are normalized. |
| Search | Preserve Unicode letters rather than applying Python `text-unidecode` transliteration. Search result ordering and non-Latin matching can therefore differ. |
| Search authentication | The public suggestion CDN receives no temporary AWS credentials. |
| Credentials | Optional private JSON file scoped to origin and app key, written atomically with mode 0600. Invalid, stale, oversized, publicly readable or symlinked cached files are ignored. No executable serialization. |
| Cache scope | Credentials survive separate CLI/node invocations. Resource cache lives within a client/process; HTTP mode retains it between requests. A fresh per-item CLI process does not share resource responses. |
| Resource cache | Bounded to 128 entries per client by default, auxiliary response TTL 300 seconds, copies on return, `CacheTTL=0` disables it. |
| Error payloads | Typed errors instead of Python returning `None` for an upstream error object. |
| Missing fields | Optional facade scalars become null and collections become arrays. Invalid required response shapes produce errors. |
| Release/episode lookup | A 404 becomes an empty collection in the facade. Other upstream errors propagate. `exclude_episodes` skips episode fetches. |
| Episode ranges | `limit` is passed as upstream `end`, `offset` as `start`, and `season - 1` as the API season. This preserves Python's semantics; `limit` is not a count. Default end is 500. |
| HTTP transport | Context deadlines, finite request timeouts, response size caps and no redirects carrying signed credentials. |
| Ordering | Certificate countries and credit category groups have deterministic order. |

`clear_cache` affects the current client. In the n8n local-process node, it affects
only that short-lived invocation; in HTTP mode it clears the selected
locale/episode-filter client's persistent in-memory cache.
`clear_cached_credentials` also deletes the current API origin's credential file.

## What this does not change

This is still the mobile API used by upstream IMDbPie. No paid IMDb API key is
needed for that original protocol, but IMDb controls its availability. The port
does not scrape an alternate site or attempt to bypass a denied endpoint.
HTTP 401/403/429 and service errors are surfaced to n8n.

An Apache-2.0 license on this code does not grant rights to redistribute IMDb data.
The exact set of endpoints that responds can change independently of this port.

CineGo integration: the Go import path is `github.com/mhosseinab/cinego/imdbpie`. The JSON CLI is `cinego live run`; use the `CINEGO_IMDB_*` environment variables described in [the guide](live-imdb.md). Existing dataset IDs retain their 7–10 digit validation and their camelCase JSON schema. The mobile API retains the upstream 7–8 digit limit and snake_case facade fields.
