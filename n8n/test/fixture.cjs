'use strict';
const { chmodSync, mkdtempSync, writeFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');

exports.makeFixture = () => {
  const directory = mkdtempSync(join(tmpdir(), 'cinego node test '));
  const binaryPath = join(directory, 'mock executable.cjs');
  writeFileSync(binaryPath, `#!/usr/bin/env node
'use strict';
let input = '';
process.stdin.setEncoding('utf8');
process.stdin.on('data', chunk => input += chunk);
process.stdin.on('end', () => {
  const request = JSON.parse(input);
  const output = (data, code = 0) => {
    process.stdout.write(JSON.stringify({ok:true, operation:request.operation, data}), () => process.exit(code));
  };
  switch (request.query) {
    case '__error__':
      process.stdout.write(JSON.stringify({ok:false, operation:request.operation, error:{code:'http_error', message:'Upstream rejected the request', status:403, retryable:false}}), () => process.exit(1)); return;
    case '__config_error__':
      process.stdout.write(JSON.stringify({ok:false, error:{code:'invalid_configuration', message:'CineGo cache directory is unavailable', retryable:false}}), () => process.exit(2)); return;
    case '__error_wrong_operation__':
      process.stdout.write(JSON.stringify({ok:false, operation:'wrong_operation', error:{code:'upstream_error', message:'An error for another request', retryable:false}}), () => process.exit(1)); return;
    case '__invalid_json__': process.stdout.write('not json'); return;
    case '__big__': process.stdout.write('x'.repeat(100000)); return;
    case '__stderr__': process.stderr.write('x'.repeat(100000)); setInterval(() => {}, 1000); return;
    case '__hang__': setInterval(() => {}, 1000); return;
    case '__exit_success__': output({unexpected:true}, 1); return;
    case '__wrong_operation__': process.stdout.write(JSON.stringify({ok:true, operation:'wrong_operation', data:{}})); return;
    case '__no_data__': process.stdout.write(JSON.stringify({ok:true, operation:request.operation})); return;
    case '__false__': output(false); return;
    case '__null__': output(null); return;
    case '__array__': output([{imdb_id:'tt0133093'}, {imdb_id:'tt0234215'}]); return;
    case '__empty__': output([]); return;
    default: output({request, argv:process.argv.slice(2)});
  }
});
`);
  chmodSync(binaryPath, 0o700);
  return { directory, binaryPath };
};
