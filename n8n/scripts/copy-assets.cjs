'use strict';
const { copyFileSync, mkdirSync } = require('node:fs');
const { resolve } = require('node:path');
const destination = resolve(__dirname, '../dist/nodes/Cinego');
mkdirSync(destination, { recursive: true });
for (const name of ['cinego.svg', 'Cinego.node.json']) {
  copyFileSync(resolve(__dirname, '../nodes/Cinego', name), resolve(destination, name));
}
