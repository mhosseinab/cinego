# CineGo IMDb for n8n

A private node for self-hosted n8n that reads live IMDb metadata through the
**same `cinego` executable** used for dataset commands. The node sends JSON to
`cinego live run`; authentication, signing, parsing and credential caching live
inside CineGo. No Python or separate IMDbPie executable is needed.

This node exposes the live IMDbPie-compatible API. Its output uses snake_case
fields. Use CineGo's existing dataset HTTP API for local database lookups; those
routes keep their existing camelCase fields.

## Install

From a source checkout, build CineGo at the repository root and the adapter in
this directory:

```bash
make build
cd n8n
npm ci --ignore-scripts
npm run build
npm pack
```

`make build` needs Go 1.26+; the node build uses Node.js 24+. Neither toolchain is
needed in the runtime image. The npm tarball includes compiled node files,
workflow examples and notices.

For Docker, use the repository's [n8n image recipe](../deploy/n8n/Dockerfile) and
the instructions in the [main README](../README.md). To install manually:

1. Put CineGo at `/usr/local/bin/cinego`, or set `CINEGO_BINARY` to another
   **absolute** executable path.
2. Copy the complete contents of this package's `dist/` into a custom node
   directory such as `/opt/n8n-custom/`.
3. Set `N8N_CUSTOM_EXTENSIONS=/opt/n8n-custom`. The node must resolve n8n's own
   `n8n-workflow` package. The official Docker installation documents
   `NODE_PATH=/usr/local/lib/node_modules/n8n/node_modules` for this layout.
4. Restart n8n and add **CineGo IMDb** from the node picker.

In Docker, CineGo and the adapter must be inside the n8n container. In queue
mode, install both on every worker and on any main instance that runs manual
executions. Give the n8n user a writable `CINEGO_IMDB_CACHE_DIR` so temporary
credentials can be reused between node invocations. `CINEGO_IMDB_LOCALE` sets
the default locale.

The node calls the binary directly, with `['live', 'run']` as fixed arguments and
`shell: false`. All workflow values go through JSON on stdin. The executable
path is selected by the administrator, not by workflow expressions.

The node does not depend on n8n's Execute Command node. Enabling Execute Command
is unnecessary.

## Use the node

Choose **Raw** for the original IMDbPie client payload or **Normalized** for one
of its 13 facade operations. Raw mode offers all 54 operations, including cache
utilities. Enter an IMDb ID or a search query. Fields accept n8n expressions
such as `{{ $json.imdb_id }}`.

For a movie lookup, choose **Normalized → Get Title**, then provide
`tt0133093`. Output includes `imdb_id`, `title`, `year`, `rating`, `plot_outline`,
`runtime`, `genres`, `image`, `directors`, `writers`, `stars` and other available
metadata. Unknown optional fields are null. Episode collections contain IDs.

For detailed episode requests, **Episode End Index** maps to IMDbPie's `limit`
argument. The upstream API treats it as an end index; **Offset** is the start
index.

| Option | Default | Meaning |
| --- | --- | --- |
| Exclude Episodes | Off | Exclude TV episodes from title results |
| Locale | Empty | Use CineGo's default, or override with `de_AT`, `en_US`, etc. |
| Split Results Into Items | On | Turn each element of a top-level result array into an n8n item |
| Timeout | 30 seconds | Whole live request deadline, between 1 and 300 seconds |

Object results become the output item's JSON directly. With splitting enabled,
each array element becomes an item. With splitting disabled, arrays are returned
under `data`. Scalar or null results are returned under `value`, including
`false` from `title_exists`. An empty split array produces no output items. All
results retain their input-item link.

Normal n8n error handling applies. With **Continue on Fail** enabled, an
unsuccessful input produces an item shaped like this:

```json
{
  "error": {
    "code": "upstream_http",
    "message": "IMDb endpoint returned HTTP 403",
    "status": 403,
    "retryable": false
  }
}
```

Later input items continue. The exact code/message come from CineGo, and `status`
is present when available. Canceling a workflow stops the subprocess and does
not continue through remaining inputs.

`clear_cache` clears the current process's in-memory cache. Each node item starts
a new process, so this operation is mainly useful through `cinego live serve`.
`clear_cached_credentials` also deletes persisted temporary credentials and
therefore has an effect across node invocations.

## Example workflows

Import JSON from `examples/` with **Import from File**:

- `get-title.json`: Manual Trigger → CineGo → normalized movie metadata.
- `search-titles.json`: Manual Trigger → CineGo → one item per search result.
- `http-request.json`: Manual Trigger → built-in HTTP Request → CineGo's live
  HTTP service.

The private-node examples use the `CUSTOM.cinego` type loaded by
`N8N_CUSTOM_EXTENSIONS`. For an npm-package installation, the type is
`n8n-nodes-cinego.cinego`; re-add the node in the editor or update that type in
the example JSON.

## HTTP mode and n8n Cloud

The process-based private node requires self-hosted n8n. For n8n Cloud, run
`cinego live serve --addr 0.0.0.0:8081` on your own host, with
`CINEGO_IMDB_API_TOKEN` set to a strong random token. Expose that service through
HTTPS and use the built-in HTTP Request node.

In the HTTP example, replace `http://cinego-live:8081/v1/execute` with the
service's reachable HTTPS URL. Create an n8n **Header Auth** credential whose
header name is `Authorization` and value is `Bearer YOUR_TOKEN`, then select it
on the node. Keep the actual token in credentials rather than workflow JSON.
The HTTP response retains the protocol envelope; operation data is under
`$json.data`.

## Tests and registry checks

```bash
npm test
```

This builds the adapter and exercises the actual node class and real subprocess
fixtures. Tests cover JSON transport, fixed command arguments, shell
metacharacters, timeouts, cancellation, limits, startup/upstream error envelopes,
item linking, array/scalar output and Continue on Fail.

After building CineGo into the repository's `dist/cinego`, run the checks that
use the actual binary:

```bash
npm run check:registry
npm run test:integration
```

Set `CINEGO_BINARY` to an absolute path for another build location. The registry
check compares the node's full operation lists to `cinego live operations`.
The integration tests call the actual CineGo executable through the adapter,
validate IDs without a dataset database, preserve errors/item mapping, and make
a normalized search against a local HTTP fixture. These tests are offline and
do not establish IMDb service availability.

The adapter uses pinned TypeScript 5.9.3 and `n8n-workflow` 2.50.6 for development.
Its npm manifest is private to avoid accidental publication; the tarball can
still be installed locally.

## References and attribution

- [CineGo repository](https://github.com/mhosseinab/cinego)
- [Official private-node installation](https://docs.n8n.io/connect/create-nodes/deploy-your-node/install-private-nodes.md)
- [Official Execute Command availability](https://docs.n8n.io/integrations/builtin/core-nodes/n8n-nodes-base.executecommand/)
- [Original IMDbPie source](https://github.com/richardARPANET/imdb-pie)

This adapter is Apache-2.0 licensed. It adapts the IMDbPie Go node and the
operation names/behavior of IMDbPie 5.8.1. See `NOTICE`, `LICENSE`, and CineGo's
`PROVENANCE.md`. The code license does not license IMDb's data.
