'use strict';
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const { isAbsolute, resolve } = require('node:path');
const { RAW_OPERATIONS, NORMALIZED_OPERATIONS } = require('../dist/nodes/Cinego/operations.js');

const binary = process.env.CINEGO_BINARY ?? resolve(__dirname, '../../dist/cinego');
if (!isAbsolute(binary)) throw new Error('CINEGO_BINARY must be an absolute path');
const actual = JSON.parse(execFileSync(binary, ['live', 'operations'], {
  encoding: 'utf8', timeout: 10000, maxBuffer: 1024 * 1024,
}));
assert.deepEqual(actual.raw, [...RAW_OPERATIONS].sort(), 'CineGo raw operation registry differs from the node');
assert.deepEqual(actual.normalized, [...NORMALIZED_OPERATIONS].sort(), 'CineGo normalized operation registry differs from the node');
process.stdout.write(`CineGo and n8n agree: ${actual.raw.length} raw and ${actual.normalized.length} normalized operations.\n`);
