import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';

const assetsDir = path.resolve(import.meta.dirname, '..', 'dist', 'assets');
const MAX_CORE_JS_BYTES = 180 * 1024;
const MAX_CSS_BYTES = 25 * 1024;

if (!fs.existsSync(assetsDir)) {
  console.error('dist/assets not found; run pnpm run build first.');
  process.exit(1);
}

let coreJsTotal = 0;
let cssTotal = 0;
for (const name of fs.readdirSync(assetsDir)) {
  const full = path.join(assetsDir, name);
  if (!fs.statSync(full).isFile()) continue;
  const gzipped = zlib.gzipSync(fs.readFileSync(full)).length;
  if (name.endsWith('.js') && !name.startsWith('chunk-tiptap') && !name.startsWith('chunk-codemirror') && !name.startsWith('chunk-heavy')) {
    coreJsTotal += gzipped;
    console.log(`JS  ${name}: ${(gzipped / 1024).toFixed(2)} KiB gzip`);
  } else if (name.endsWith('.css')) {
    cssTotal += gzipped;
    console.log(`CSS ${name}: ${(gzipped / 1024).toFixed(2)} KiB gzip`);
  }
}

let failed = false;
if (coreJsTotal > MAX_CORE_JS_BYTES) {
  console.error(`Core JS budget exceeded: ${(coreJsTotal / 1024).toFixed(2)} KiB > 180.00 KiB`);
  failed = true;
}
if (cssTotal > MAX_CSS_BYTES) {
  console.error(`CSS budget exceeded: ${(cssTotal / 1024).toFixed(2)} KiB > 25.00 KiB`);
  failed = true;
}
if (failed) process.exit(1);
console.log(`Bundle budget passed: core JS ${(coreJsTotal / 1024).toFixed(2)} KiB / 180 KiB, CSS ${(cssTotal / 1024).toFixed(2)} KiB / 25 KiB.`);
