import fs from 'node:fs';
import path from 'node:path';
import { findScrollableFlexViolations } from './layout-guard.mjs';

const webRoot = path.resolve(import.meta.dirname, '..');
const tokenDir = path.join(webRoot, 'src', 'shared', 'tokens');
const scanDirs = ['app', 'features', 'shared/ui', 'shared/api', 'shared/utils'].map((d) =>
  path.join(webRoot, 'src', d)
);

function walk(dir, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walk(full, out);
    else if (/\.(css|ts|tsx)$/.test(entry.name)) out.push(full);
  }
  return out;
}

// 1. Collect all registered custom properties from shared/tokens/*.css
const registeredTokens = new Set();
const violations = [];
for (const file of walk(tokenDir)) {
  if (!file.endsWith('.css')) continue;
  const content = fs.readFileSync(file, 'utf8');
  for (const m of content.matchAll(/(--[a-z0-9-]+)\s*:/gi)) {
    registeredTokens.add(m[1]);
  }
  // Check light-dark() does not receive obvious non-color shadow fragments
  for (const m of content.matchAll(/light-dark\(([^)]+)\)/g)) {
    const args = m[1];
    if (/\b\d+px\b/.test(args)) {
      violations.push(`${path.relative(webRoot, file)}: non-color arg in light-dark(${args})`);
    }
  }
}

// 2. Scan application/UI source files
const hexColorRe = /#[0-9a-fA-F]{3,8}\b/g;
const rawColorFnRe = /\b(?:rgba?|hsla?)\s*\(/g;
const varRefRe = /var\((--[a-z0-9-]+)/gi;
const transitionAllRe = /\btransition\s*:\s*all\b/i;
const layoutTransitionRe = /\btransition-property\s*:[^;]*\b(width|height|inline-size|block-size)\b/i;
const globalReducedKillRe = /\*\s*\{[^}]*0\.01ms\s*!important/s;

for (const dir of scanDirs) {
  for (const file of walk(dir)) {
    const rel = path.relative(webRoot, file);
    const content = fs.readFileSync(file, 'utf8');
    // Skip pure URL/fragment checks in comments only loosely; check raw lines for code hygiene
    if (file.endsWith('.css')) {
      for (const m of content.matchAll(hexColorRe)) {
        violations.push(`${rel}: hardcoded hex color ${m[0]}`);
      }
      for (const m of content.matchAll(rawColorFnRe)) {
        violations.push(`${rel}: hardcoded color function ${m[0]}`);
      }
      if (transitionAllRe.test(content)) {
        violations.push(`${rel}: forbidden transition: all`);
      }
      if (layoutTransitionRe.test(content)) {
        violations.push(`${rel}: forbidden layout property transition`);
      }
      if (globalReducedKillRe.test(content)) {
        violations.push(`${rel}: forbidden global 0.01ms !important override`);
      }
    }
    for (const m of content.matchAll(varRefRe)) {
      const name = m[1];
      if (!registeredTokens.has(name)) {
        violations.push(`${rel}: unregistered CSS token ${name}`);
      }
    }
    violations.push(...findScrollableFlexViolations(rel, content));
  }
}

if (violations.length > 0) {
  console.error('Design token gate failed:');
  for (const v of violations) console.error('  -', v);
  process.exit(1);
}

console.log(`Design token gate passed (${registeredTokens.size} registered tokens, 0 violations).`);
