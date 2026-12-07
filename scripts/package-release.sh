#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

test -f n8n/dist/nodes/Cinego/Cinego.node.js
for target in linux-amd64 linux-arm64 darwin-arm64; do
  binary="cinego-$target"
  test -x "dist/$binary"
  tar czf "dist/$binary.tar.gz" -C dist "$binary" -C .. \
    README.md LICENSE PROVENANCE.md THIRD_PARTY_NOTICES.md \
    imdbpie/LICENSE imdbpie/NOTICE \
    docs/live-imdb.md docs/live-imdb-operations.md docs/live-imdb-compatibility.md \
    n8n/dist n8n/examples n8n/README.md n8n/LICENSE n8n/NOTICE \
    deploy/n8n/Dockerfile.prebuilt
done

package_version="$(node -p 'require("./n8n/package.json").version')"
(cd n8n && npm pack --ignore-scripts --pack-destination ../dist)

(
  cd dist
  sha256sum cinego-linux-amd64.tar.gz cinego-linux-arm64.tar.gz \
    cinego-darwin-arm64.tar.gz "n8n-nodes-cinego-$package_version.tgz" > SHA256SUMS
)
