import fs from 'node:fs';
import path from 'node:path';
import zlib from 'node:zlib';

const distDir = path.resolve(import.meta.dirname, '..', 'dist');
const assetsDir = path.join(distDir, 'assets');
const indexHtmlPath = path.join(distDir, 'index.html');
const MAX_CORE_JS_BYTES = 180 * 1024;
const MAX_CSS_BYTES = 25 * 1024;
const MAX_LAZY_FEATURE_CHUNK_BYTES = 60 * 1024;

if (!fs.existsSync(assetsDir) || !fs.existsSync(indexHtmlPath)) {
  console.error('dist/index.html or dist/assets not found; run pnpm run build first.');
  process.exit(1);
}

const indexHtml = fs.readFileSync(indexHtmlPath, 'utf8');
const initialAssets = new Set();
for (const m of indexHtml.matchAll(/(?:src|href)=["']\/?assets\/([^"'?#]+)["']/g)) {
  initialAssets.add(m[1]);
}

let coreJsTotal = 0;
let cssTotal = 0;
let failed = false;

for (const name of fs.readdirSync(assetsDir).sort()) {
  const full = path.join(assetsDir, name);
  if (!fs.statSync(full).isFile()) continue;
  const gzipped = zlib.gzipSync(fs.readFileSync(full)).length;
  const kib = (gzipped / 1024).toFixed(2);
  if (name.endsWith('.js')) {
    if (initialAssets.has(name)) {
      coreJsTotal += gzipped;
      console.log(`CORE JS  ${name}: ${kib} KiB gzip`);
    } else if (
      name.startsWith('chunk-tiptap') ||
      name.startsWith('chunk-codemirror') ||
      name.startsWith('chunk-heavy')
    ) {
      console.log(`HEAVY JS ${name}: ${kib} KiB gzip (lazy)`);
    } else {
      console.log(`LAZY JS  ${name}: ${kib} KiB gzip`);
      if (gzipped > MAX_LAZY_FEATURE_CHUNK_BYTES) {
        console.error(`Lazy feature chunk budget exceeded (${name}): ${kib} KiB > 60.00 KiB`);
        failed = true;
      }
    }
  } else if (name.endsWith('.css')) {
    if (initialAssets.has(name) || !name.startsWith('chunk-')) {
      cssTotal += gzipped;
      console.log(`CORE CSS ${name}: ${kib} KiB gzip`);
    } else {
      console.log(`LAZY CSS ${name}: ${kib} KiB gzip`);
    }
  }
}

if (coreJsTotal > MAX_CORE_JS_BYTES) {
  console.error(`Core JS budget exceeded: ${(coreJsTotal / 1024).toFixed(2)} KiB > 180.00 KiB`);
  failed = true;
}
if (cssTotal > MAX_CSS_BYTES) {
  console.error(`CSS budget exceeded: ${(cssTotal / 1024).toFixed(2)} KiB > 25.00 KiB`);
  failed = true;
}
if (failed) process.exit(1);
console.log(
  `Bundle budget passed: initial core JS ${(coreJsTotal / 1024).toFixed(2)} KiB / 180 KiB, CSS ${(cssTotal / 1024).toFixed(2)} KiB / 25 KiB.`
);
