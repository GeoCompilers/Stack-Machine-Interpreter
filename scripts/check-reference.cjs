// Проверяет или перезаписывает наблюдения веб-референса для выбранного JSON-корпуса и его закреплённой версии L0.js.
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {ensureStack, runReference} = require('./reference-runner.cjs');
const {saveFile, loadBundle, reference, historicalReferences} = require('./reference-bundle.cjs');

const corpora = {
  interpreter: 'interpreter/reference.json',
  sm: 'sm_reference.json',
  sexp: 'sexp_reference.json',
  language: 'language_reference.json',
  'switch-sm': 'switch_sm_reference.json',
  listing: 'listing_reference.json',
  functions: 'functions_reference.json',
};

function observe(name, test, run) {
  const execute = mode => run({mode, source: test.source, input: test.input ?? '0'});
  const values = result => ({output: result.output, message: result.message});
  const program = result => {
    assert(result.program, `${test.name}: reference did not produce JSON: ${result.message}`);
    return JSON.parse(result.program);
  };
  if (name === 'listing') {
    const code = execute('sm');
    const text = run({mode: 'sm', source: test.source, input: '0', format: 'text'});
    assert.equal(text.message, '', test.name);
    return {...test, instructions: program(code), listing: text.program,
      expected: test.difference ? test.expected : text.program};
  }
  if (name === 'sm') {
    const ast = run({source: test.source, input: '0'});
    const code = run({mode: 'sm', source: test.source, input: '0'});
    return {...test, program: program(ast), instructions: program(code),
      ...values(execute('sm')), eval: values(execute('eval'))};
  }
  const direct = execute('eval');
  if (name === 'functions') {
    const reference = values(direct);
    return {...test, program: program(direct), reference,
      expected: test.difference ? test.expected : reference};
  }
  if (name === 'interpreter') return {...test, program: program(direct), ...values(direct)};
  const sm = test.interpreterOnly ? null : execute('sm');
  if (name === 'sexp') {
    return {...test, program: program(direct), instructions: program(sm), message: sm.message,
      eval: values(direct), sm: values(sm)};
  }
  return {...test, program: program(direct), ...(sm ? {instructions: program(sm)} : {}),
    reference: {eval: values(direct), sm: sm ? values(sm) : null}};
}

function main() {
  ensureStack();
  const [mode, name, bundlePath, ...extra] = process.argv.slice(2);
  assert(['--check', '--record'].includes(mode) && Object.hasOwn(corpora, name) && !extra.length,
    'Usage: node scripts/check-reference.cjs --check|--record interpreter|sm|sexp|language|switch-sm|listing|functions [/path/to/L0.js]');
  const filename = path.resolve(__dirname, '../tests/testdata', corpora[name]);
  const catalogue = JSON.parse(fs.readFileSync(filename, 'utf8'));
  const pinned = [reference, ...historicalReferences].find(ref => ref.sha256 === catalogue.reference.sha256);
  assert(bundlePath || pinned, 'Supply the historical bundle path for this corpus');
  const bundle = bundlePath ? fs.readFileSync(bundlePath, 'utf8') : loadBundle(
    path.resolve(__dirname, '../.cache', pinned.filename), {
      sha256: pinned.sha256,
      download: () => execFileSync('curl', ['-fLsS', '--max-time', '30', pinned.url], {maxBuffer: 16 * 1024 * 1024}),
    }).toString('utf8');
  const sha256 = crypto.createHash('sha256').update(bundle).digest('hex');
  assert.equal(sha256, catalogue.reference.sha256, `${name} requires its pinned L0.js; set REFERENCE_JS to the matching version`);
  const run = options => runReference(bundle, options);
  const result = {...catalogue, cases: catalogue.cases.map(test => observe(name, test, run))};
  if (name === 'sm') {
    result.rejected = catalogue.rejected.map(test => {
      const ast = run({source: test.source});
      const sm = run({mode: 'sm', source: test.source});
      assert(!ast.program || !sm.program, `${test.name}: previously rejected source is now accepted`);
      return {...test, message: ast.message || sm.message};
    });
  }
  if (mode === '--record') saveFile(filename, JSON.stringify(result, null, 2) + '\n');
  else assert.deepEqual(result, catalogue);
  console.log(`${result.cases.length} ${name} cases (${mode}); SHA-256 ${sha256}`);
}

try { main(); } catch (error) { console.error(error.message || String(error)); process.exitCode = 1; }
