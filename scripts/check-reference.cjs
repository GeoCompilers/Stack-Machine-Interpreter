// Проверяет или перезаписывает наблюдения веб-референса для актуального корпуса функций и закреплённой версии L0.js.
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {ensureStack, runReference} = require('./reference-runner.cjs');
const {saveFile, loadBundle, reference} = require('./reference-bundle.cjs');

function main() {
  ensureStack();
  const [mode, bundlePath, ...extra] = process.argv.slice(2);
  assert(['--check', '--record'].includes(mode) && !extra.length,
    'Usage: node scripts/check-reference.cjs --check|--record [/path/to/L0.js]');
  const filename = path.resolve(__dirname, '../tests/testdata/functions_reference.json');
  const catalogue = JSON.parse(fs.readFileSync(filename, 'utf8'));
  const bundle = bundlePath ? fs.readFileSync(bundlePath, 'utf8') : loadBundle(
    path.resolve(__dirname, '../.cache', reference.filename), {
      sha256: reference.sha256,
      download: () => execFileSync('curl', ['-fLsS', '--max-time', '30', reference.url], {maxBuffer: 16 * 1024 * 1024}),
    }).toString('utf8');
  const sha256 = crypto.createHash('sha256').update(bundle).digest('hex');
  assert.equal(sha256, catalogue.reference.sha256, 'Functions corpus requires its pinned L0.js');
  const result = {...catalogue, cases: catalogue.cases.map(test => {
    const observed = runReference(bundle, {source: test.source, input: test.input ?? '0'});
    assert(observed.program, `${test.name}: reference did not produce an AST`);
    const reference = {output: observed.output, message: observed.message};
    return {...test, program: JSON.parse(observed.program), reference,
      expected: test.difference ? test.expected : reference};
  })};
  if (mode === '--record') saveFile(filename, JSON.stringify(result, null, 2) + '\n');
  else assert.deepEqual(result, catalogue);
  console.log(`${result.cases.length} function cases (${mode}); SHA-256 ${sha256}`);
}

try { main(); } catch (error) { console.error(error.message || String(error)); process.exitCode = 1; }
