'use strict';
const assert = require('node:assert/strict');
const { test, after } = require('node:test');
const { existsSync } = require('node:fs');
const http = require('node:http');
const { isAbsolute, resolve } = require('node:path');
const { Cinego } = require('../dist/nodes/Cinego/Cinego.node.js');
const { runBinary } = require('../dist/nodes/Cinego/binary.js');

const binary = process.env.CINEGO_BINARY ?? resolve(__dirname, '../../dist/cinego');
assert.ok(isAbsolute(binary) && existsSync(binary), 'Build CineGo first, then set CINEGO_BINARY to its absolute path');
const original = new Map();
for (const name of ['CINEGO_BINARY', 'CINEGO_IMDB_CACHE_DIR', 'CINEGO_IMDB_BASE_URL', 'CINEGO_IMDB_SEARCH_BASE_URL', 'CINEGO_IMDB_LOCALE']) {
  original.set(name, process.env[name]);
}
process.env.CINEGO_BINARY = binary;
process.env.CINEGO_IMDB_CACHE_DIR = 'off';
process.env.CINEGO_IMDB_LOCALE = 'en_US';
after(() => {
  for (const [name, value] of original) {
    if (value === undefined) delete process.env[name];
    else process.env[name] = value;
  }
});

function execute(parameters, continueOnFail = false) {
  const context = {
    getInputData: () => parameters.map((_, index) => ({ json: { index } })),
    getNodeParameter: (name, index, fallback) => parameters[index][name] ?? fallback,
    getExecutionCancelSignal: () => undefined,
    continueOnFail: () => continueOnFail,
    getNode: () => ({ id: 'integration', name: 'CineGo IMDb', type: 'CUSTOM.cinego', typeVersion: 1, position: [0, 0], parameters: {} }),
  };
  return new Cinego().execute.call(context);
}

test('real CineGo executable validates an ID without opening a dataset database', async () => {
  assert.equal(await runBinary({ operation: 'validate_imdb_id', id: 'tt0133093' }), true);
  const [results] = await execute([{ operation: 'validate_imdb_id', id: 'tt0133093' }]);
  assert.deepEqual(results, [{ json: { value: true }, pairedItem: { item: 0 } }]);
});

test('real CineGo errors retain their input mapping and allow the next item to run', async () => {
  const [results] = await execute([
    { operation: 'validate_imdb_id', id: 'not-an-id' },
    { operation: 'validate_imdb_id', id: 'nm0000206' },
  ], true);
  assert.equal(results.length, 2);
  assert.equal(results[0].json.error.retryable, false);
  assert.match(results[0].json.error.message, /IMDb ID/i);
  assert.deepEqual(results[0].pairedItem, { item: 0 });
  assert.deepEqual(results[1], { json: { value: true }, pairedItem: { item: 1 } });
});

test('node to CineGo to local IMDb fixture returns normalized search items', async () => {
  let requests = 0;
  const fixture = http.createServer((request, response) => {
    requests += 1;
    assert.match(request.url, /^\/suggests\//);
    assert.equal(request.headers.authorization, undefined);
    response.setHeader('content-type', 'application/javascript');
    response.end('imdb$matrix({"d":[{"id":"tt0133093","l":"The Matrix","y":1999,"q":"feature"}]});');
  });
  await new Promise(resolve => fixture.listen(0, '127.0.0.1', resolve));
  const url = `http://127.0.0.1:${fixture.address().port}`;
  const oldBase = process.env.CINEGO_IMDB_BASE_URL;
  const oldSearch = process.env.CINEGO_IMDB_SEARCH_BASE_URL;
  process.env.CINEGO_IMDB_BASE_URL = url;
  process.env.CINEGO_IMDB_SEARCH_BASE_URL = url;
  try {
    const [results] = await execute([{ operation: 'search_for_title', query: 'The Matrix', format: 'normalized' }]);
    assert.equal(requests, 1);
    assert.deepEqual(results, [{
      json: { imdb_id: 'tt0133093', title: 'The Matrix', year: 1999, type: 'feature' },
      pairedItem: { item: 0 },
    }]);
  } finally {
    if (oldBase === undefined) delete process.env.CINEGO_IMDB_BASE_URL;
    else process.env.CINEGO_IMDB_BASE_URL = oldBase;
    if (oldSearch === undefined) delete process.env.CINEGO_IMDB_SEARCH_BASE_URL;
    else process.env.CINEGO_IMDB_SEARCH_BASE_URL = oldSearch;
    await new Promise(resolve => fixture.close(resolve));
  }
});
