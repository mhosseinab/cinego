'use strict';
const assert = require('node:assert/strict');
const { test, after } = require('node:test');
const { rmSync } = require('node:fs');
const { Cinego } = require('../dist/nodes/Cinego/Cinego.node.js');
const { RAW_OPERATIONS, NORMALIZED_OPERATIONS } = require('../dist/nodes/Cinego/operations.js');
const { makeFixture } = require('./fixture.cjs');

const fixture = makeFixture();
const previousBinary = process.env.CINEGO_BINARY;
process.env.CINEGO_BINARY = fixture.binaryPath;
after(() => {
  if (previousBinary === undefined) delete process.env.CINEGO_BINARY;
  else process.env.CINEGO_BINARY = previousBinary;
  rmSync(fixture.directory, { recursive: true, force: true });
});

function execute(parameters, { continueOnFail = false, signal } = {}) {
  const context = {
    getInputData: () => parameters.map((_, i) => ({ json: { index: i } })),
    getNodeParameter: (name, index, fallback) => parameters[index][name] ?? fallback,
    getExecutionCancelSignal: () => signal,
    continueOnFail: () => continueOnFail,
    getNode: () => ({ id: 'test', name: 'CineGo', type: 'CUSTOM.cinego', typeVersion: 1, position: [0, 0], parameters: {} }),
  };
  return new Cinego().execute.call(context);
}
const search = (query, options = {}) => ({ operation: 'search_for_title', query, options });

test('exposes all 54 client and 13 facade operations', () => {
  assert.equal(RAW_OPERATIONS.length, 54);
  assert.equal(NORMALIZED_OPERATIONS.length, 13);
  assert.ok(NORMALIZED_OPERATIONS.every(operation => RAW_OPERATIONS.includes(operation)));
  assert.equal(new Set(RAW_OPERATIONS).size, RAW_OPERATIONS.length);
});

test('splits result arrays and preserves each input item mapping', async () => {
  const [results] = await execute([search('__array__'), search('__array__')]);
  assert.equal(results.length, 4);
  assert.deepEqual(results.map(item => item.pairedItem), [{ item: 0 }, { item: 0 }, { item: 1 }, { item: 1 }]);
  assert.deepEqual(results[0].json, { imdb_id: 'tt0133093' });
});

test('can keep result arrays in one item and wraps scalar values', async () => {
  const [results] = await execute([search('__array__', { splitResults: false }), search('__false__'), search('__null__')]);
  assert.deepEqual(results[0].json, { data: [{ imdb_id: 'tt0133093' }, { imdb_id: 'tt0234215' }] });
  assert.deepEqual(results[1].json, { value: false });
  assert.deepEqual(results[2].json, { value: null });
});

test('forwards locale, normalized format and detailed episode options', async () => {
  const [results] = await execute([
    { operation: 'get_title', id: ' tt0133093 ', format: 'normalized', options: { locale: 'de_AT', excludeEpisodes: true, timeoutSeconds: 42 } },
    { operation: 'get_title_episodes_detailed', id: 'tt0944947', season: 2, limit: 50, offset: 3, region: 'AT' },
  ]);
  assert.deepEqual(results[0].json.request, { operation: 'get_title', format: 'normalized', timeout_seconds: 42, exclude_episodes: true, locale: 'de_AT', id: 'tt0133093' });
  assert.deepEqual(results[1].json.request, { operation: 'get_title_episodes_detailed', format: 'raw', timeout_seconds: 30, exclude_episodes: false, id: 'tt0944947', season: 2, limit: 50, offset: 3, region: 'AT' });
});

test('continueOnFail emits structured paired errors and processes subsequent items', async () => {
  const [results] = await execute([search('__error__'), search('The Matrix')], { continueOnFail: true });
  assert.equal(results.length, 2);
  assert.equal(results[0].json.error.code, 'http_error');
  assert.equal(results[0].json.error.status, 403);
  assert.deepEqual(results[0].pairedItem, { item: 0 });
  assert.equal(results[1].json.request.query, 'The Matrix');
  assert.deepEqual(results[1].pairedItem, { item: 1 });
});

test('normal errors stop execution when continueOnFail is disabled', async () => {
  await assert.rejects(execute([search('__error__'), search('unreached')]), /Upstream rejected the request/);
});

test('rejects unsupported operations, unsupported formats and invalid timeouts', async () => {
  for (const params of [
    { operation: 'not_an_operation', id: 'tt0133093' },
    { operation: 'get_title_images', id: 'tt0133093', format: 'normalized' },
    { operation: 'get_title', id: 'tt0133093', format: 'other' },
    search('The Matrix', { timeoutSeconds: 0 }),
    search('The Matrix', { timeoutSeconds: 301 }),
  ]) await assert.rejects(execute([params]));
});

test('cancellation stops a workflow even with continueOnFail enabled', async () => {
  const controller = new AbortController();
  const result = execute([search('__hang__'), search('unreached')], { signal: controller.signal, continueOnFail: true });
  setTimeout(() => controller.abort(), 150);
  await assert.rejects(result, /canceled/);
});

test('an empty split array yields no items', async () => {
  assert.deepEqual(await execute([search('__empty__')]), [[]]);
});
