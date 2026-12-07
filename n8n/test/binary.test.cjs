'use strict';
const assert = require('node:assert/strict');
const { test, after } = require('node:test');
const { existsSync, rmSync } = require('node:fs');
const { join } = require('node:path');
const { runBinary } = require('../dist/nodes/Cinego/binary.js');
const { makeFixture } = require('./fixture.cjs');

const fixture = makeFixture();
after(() => rmSync(fixture.directory, { recursive: true, force: true }));
const request = (query) => ({ operation: 'search_for_title', query, timeout_seconds: 1 });
const run = (query, options = {}) => runBinary(request(query), { binaryPath: fixture.binaryPath, ...options });

test('passes query as JSON data, never shell syntax or arguments', async () => {
  const marker = join(fixture.directory, 'should-not-exist');
  const query = `'; $(touch "${marker}"); \`touch "${marker}"\` && echo "\n雪 فیلم"`;
  const result = await run(query);
  assert.equal(result.request.query, query);
  assert.deepEqual(result.argv, ['live', 'run']);
  assert.equal(existsSync(marker), false);
});

test('preserves successful false and null payloads', async () => {
  assert.equal(await run('__false__'), false);
  assert.equal(await run('__null__'), null);
});

test('surfaces structured upstream errors on nonzero process exit', async () => {
  await assert.rejects(run('__error__'), (error) => {
    assert.deepEqual(error.details, { code: 'http_error', message: 'Upstream rejected the request', status: 403, retryable: false });
    return true;
  });
});

test('preserves pre-request configuration errors without an operation field', async () => {
  await assert.rejects(run('__config_error__'), (error) => {
    assert.equal(error.details.code, 'invalid_configuration');
    assert.equal(error.message, 'CineGo cache directory is unavailable');
    return true;
  });
});

test('rejects malformed, mismatched and contradictory protocol responses', async () => {
  for (const query of ['__invalid_json__', '__wrong_operation__', '__error_wrong_operation__', '__no_data__', '__exit_success__']) {
    await assert.rejects(run(query), (error) => error.details.code === 'invalid_response');
  }
});

test('terminates excessive stdout and stderr', async () => {
  await assert.rejects(run('__big__', { maxOutputBytes: 1024 }), (error) => error.details.code === 'response_too_large');
  await assert.rejects(run('__stderr__'), (error) => error.details.code === 'response_too_large');
});

test('enforces a process deadline', async () => {
  const started = Date.now();
  await assert.rejects(run('__hang__', { timeoutMs: 200 }), (error) => error.details.code === 'timeout' && error.details.retryable);
  assert.ok(Date.now() - started < 2500);
});

test('honors workflow cancellation before and during execution', async () => {
  const preCanceled = new AbortController();
  preCanceled.abort();
  await assert.rejects(run('__hang__', { signal: preCanceled.signal }), (error) => error.details.code === 'canceled');
  const controller = new AbortController();
  const result = run('__hang__', { signal: controller.signal });
  setTimeout(() => controller.abort(), 150);
  await assert.rejects(result, (error) => error.details.code === 'canceled');
});

test('rejects relative executable paths and missing executables', async () => {
  await assert.rejects(run('test', { binaryPath: 'cinego' }), (error) => error.details.code === 'invalid_configuration');
  await assert.rejects(run('test', { binaryPath: join(fixture.directory, 'missing') }), (error) => error.details.code === 'binary_unavailable');
});

test('bounds request size before spawning', async () => {
  await assert.rejects(run('x'.repeat(129 * 1024)), (error) => error.details.code === 'request_too_large');
});
