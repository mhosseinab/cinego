# Live IMDb and n8n

CineGo includes two explicit sources in one executable:

| Source | Commands | Storage/output |
| --- | --- | --- |
| Downloaded IMDb datasets | `download`, `import`, `refresh`, `get`, `search`, `serve` | Existing SQLite data and camelCase responses. |
| Unofficial IMDb mobile API | `live` | On-demand network requests; raw or normalized IMDbPie JSON. No dataset import required. |

The live client is a Go port of IMDbPie 5.8.1. It is compiled into `cinego`; there
is no second executable or Python process. The public Go package is
`github.com/mhosseinab/cinego/imdbpie`. The implementation adds no Go dependencies.

## Commands

```bash
cinego live search_for_title --query Interstellar
cinego live get_title --id tt0111161 --format normalized
cinego live get_name --id nm0000209 --format normalized
cinego live get_title_episodes_detailed --id tt0944947 --season 1
cinego live operations
```

`live operations` lists all 54 raw operations and 13 normalized operations.
See [the mapping](live-imdb-operations.md) for all endpoints. API availability is
controlled by IMDb; implementing an operation does not guarantee its endpoint
will remain available.

Raw operations return the original client payload. Normalized operations return
typed title/person/ancillary objects with the original snake_case names. Unknown
optional scalar fields become `null`; collections are arrays. For example,
normalized titles include `imdb_id`, `title`, `year`, `rating`, `runtime`,
`plot_outline`, `genres`, `image`, `stars`, `directors`, `writers`, `credits`,
`episodes`, `metacritic`, `trailer`, `spoken_languages` and `countries`.

## JSON stdin protocol

The n8n node uses this interface:

```bash
cinego live run <<'JSON'
{
  "operation": "get_title",
  "id": "tt0111161",
  "format": "normalized",
  "locale": "en_US",
  "exclude_episodes": false,
  "timeout_seconds": 30
}
JSON
```

The process accepts exactly one JSON object, at most 1 MiB. It rejects unknown
fields and extra JSON values. Success and errors each produce one JSON object on
stdout. Diagnostic output goes to stderr.

```json
{"ok":true,"operation":"validate_imdb_id","data":true}
```

```json
{"ok":false,"operation":"get_title","error":{"code":"upstream_http","message":"IMDb endpoint returned HTTP 403","status":403,"retryable":false}}
```

These are example shapes. A result may be an object, array or boolean. Exit status
is 0 for success, 1 for runtime/upstream failure, and 2 for invalid live input.
Existing dataset command errors retain their existing exit behavior.

| Field | Type | Meaning/default |
| --- | --- | --- |
| `operation` | string | Required original snake_case method name. |
| `id` | string | Title/person ID when needed. Live API IDs have seven or eight digits. |
| `query` | string | Search text when needed, at most 512 UTF-8 bytes. |
| `format` | string | `raw` (default) or `normalized`. Only the 13 facade operations accept normalized output. |
| `locale` | string | `CINEGO_IMDB_LOCALE`, otherwise `en_US`; e.g. `de_AT`. |
| `exclude_episodes` | bool | Default false. |
| `season` | integer | Detailed episode operation; first season is 1. |
| `limit` | integer | Detailed episode API end index; omitted/0 defaults to 500. |
| `offset` | integer | Detailed episode API start index, default 0. |
| `region` | string | Optional uppercase two-letter country code for detailed episodes. |
| `timeout_seconds` | integer | Overall deadline, 1..300; omitted/0 defaults to 30. |

Direct operation commands accept matching `--id`, `--query`, `--format`,
`--locale`, `--exclude-episodes`, `--season`, `--limit`, `--offset`, `--region`
and `--timeout` flags. The `limit` argument preserves Python's end-index
semantics; it is not the number of items after the offset.

## n8n node

The private **CineGo IMDb** node executes the administrator-selected CineGo binary
with `['live', 'run']`, writes JSON to stdin and unwraps the JSON result. It never
passes workflow values through a shell. The node package is a small JavaScript
adapter because n8n loads JavaScript nodes.

For source builds:

```bash
docker build -f deploy/n8n/Dockerfile -t n8n-cinego .
```

For an extracted Linux AMD64 release archive, which includes the binary and
compiled node:

```bash
docker build -f deploy/n8n/Dockerfile.prebuilt -t n8n-cinego .
```

For a Linux ARM64 release, add `--build-arg CINEGO_BINARY_FILE=cinego-linux-arm64`
and build/run the image for that architecture. Both Dockerfiles accept
`--build-arg N8N_IMAGE=your-current-n8n-image:version`. Their default is 2.50.7.

Use the resulting image in the existing n8n deployment with its existing data
volume, database configuration and environment. Install it on every worker in
queue mode. The executable and custom node must be inside n8n's container.

For a global/non-Docker installation, point `CINEGO_BINARY` at the absolute
executable path, copy the complete `n8n/dist/` contents to a custom extension
directory, configure `N8N_CUSTOM_EXTENSIONS` and ensure n8n's own `n8n-workflow`
package resolves. The [adapter README](../n8n/README.md) has details.

Set **Output Format → Normalized**, **Operation → Get Title**, and **IMDb ID →
`{{ $json.imdb_id }}`**. The resulting fields appear directly in `$json`.
Top-level result arrays split into items by default, with paired input links.
The node supports Continue On Fail, timeouts, workflow cancellation and bounded
subprocess output. It does not need n8n's Execute Command node enabled.

Private-node workflow examples use `CUSTOM.cinego`. A package installed through
npm uses `n8n-nodes-cinego.cinego`; re-add the node or change the workflow type
when switching installation methods.

## Live HTTP service

```bash
cinego live serve --addr 127.0.0.1:8081
```

This command opens no dataset database. It serves:

| Route | Behavior |
| --- | --- |
| `POST /v1/execute` | Same JSON request/result contract as `live run`. |
| `GET /v1/operations` | Raw/normalized operation lists. |
| `GET /healthz` | Process health only; does not test IMDb availability. |

Set `Content-Type: application/json`. For non-loopback listeners, set
`CINEGO_IMDB_API_TOKEN` and send `Authorization: Bearer <token>`. When a token is
configured it also protects loopback requests; the health endpoint stays public.
The server provides HTTP; use an HTTPS reverse proxy for remote access.

n8n Cloud can call a reachable hosted instance using its built-in HTTP Request
node. Configure POST, the service's `/v1/execute` URL, JSON body and an n8n Header
Auth credential containing the bearer token. This mode retains the envelope, so
the operation result is in `$json.data`. No private node needs installing in Cloud.

Input errors produce HTTP 400, invalid service tokens 401, a missing IMDb resource
404, a non-JSON request 415, upstream non-retryable/malformed responses 502,
retryable/busy failures 503, and deadlines 504. The error object's `status`
retains the upstream HTTP status when available. Upstream bodies and credentials
are not echoed. HTTP 401/403/429 denials are surfaced, not bypassed.

The service reuses clients and in-memory caches and caps concurrent requests at
16. The normal `cinego serve` remains the local dataset API, usually on port 8080.

## Configuration

| Environment variable | Purpose |
| --- | --- |
| `CINEGO_BINARY` | n8n wrapper: absolute executable path; default `/usr/local/bin/cinego`. |
| `CINEGO_IMDB_CACHE_DIR` | Credential directory; default OS user cache directory plus `cinego/imdb`. `off` disables disk persistence. |
| `CINEGO_IMDB_LOCALE` | Default live locale. |
| `CINEGO_IMDB_API_TOKEN` | Live HTTP bearer token; required for a non-loopback listener. |
| `CINEGO_IMDB_BASE_URL` | Administrator-only API origin override, useful in tests. |
| `CINEGO_IMDB_SEARCH_BASE_URL` | Administrator-only suggestion origin override. |

The last two require HTTPS except for loopback test servers. Incoming JSON never
selects URLs or executable paths. Live variables do not affect dataset commands.
The scratch CineGo image explicitly stores credentials under `/data/imdb-cache`.

Temporary credentials are written as private JSON, atomically, scoped to the
API origin and app key. Stale/invalid caches trigger renewal. A read-only cache
does not fail an otherwise valid request. No Python/pickle serialization is used.
Resource responses are cached in memory per client, 128 entries and 300 seconds
by default; separate n8n item processes share credentials, not resource responses.

## Go package

```go
client, err := imdbpie.NewClient(imdbpie.DefaultConfig())
if err != nil { return err }
title, err := imdbpie.NewFacade(client).GetTitle(ctx, "tt0111161")
```

Import `github.com/mhosseinab/cinego/imdbpie`. Named methods cover every raw
operation and all facade operations; `Client.Call(ctx, Request{...})` provides
dynamic dispatch. Clients are safe for concurrent calls. Use a context deadline.

See [compatibility](live-imdb-compatibility.md) for differences from Python:
episode IDs replace lazy objects, partial dates retain their precision, ID
validation is strict, and Unicode search is preserved instead of transliterated.
Dataset IDs still accept 7–10 digits; live IDs follow upstream's 7–8 digit limit.

## Validation and licensing

`go test ./...` uses offline fixtures by default. `make n8n-test` checks the node
and real CineGo subprocess protocol using a local mock API. Opt into the small
real IMDb check with `CINEGO_IMDB_LIVE=1 go test -run TestLive -v ./imdbpie`.

The library and adapted JSON/n8n code retain Apache-2.0; original CineGo code
remains MIT. Both notices ship in releases. See [provenance](../PROVENANCE.md)
and [third-party notices](../THIRD_PARTY_NOTICES.md). These code licences do not
grant rights to IMDb data or guarantee availability of the unofficial service.
