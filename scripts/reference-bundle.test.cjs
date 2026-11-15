// Проверяет загрузку и повторное использование кеша, контрольную сумму и сохранность файла при сбое скачивания.
const test = require('node:test');
const assert = require('node:assert/strict');
const crypto = require('node:crypto');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {loadBundle} = require('./reference-bundle.cjs');

test('a missing pinned bundle is downloaded once and then reused offline', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'reference bundle '));
  t.after(() => fs.rmSync(directory, {recursive: true, force: true}));
  const filename = path.join(directory, '.cache', 'L0.js');
  const bundle = Buffer.from('verified reference');
  const sha256 = crypto.createHash('sha256').update(bundle).digest('hex');
  let downloads = 0;
  const download = () => { downloads++; return bundle; };
  assert.deepEqual(loadBundle(filename, {sha256, download}), bundle);
  assert.deepEqual(loadBundle(filename, {sha256, download: () => {throw new Error('network unavailable');}}), bundle);
  assert.equal(downloads, 1);
  assert.deepEqual(fs.readFileSync(filename), bundle);
  assert.deepEqual(fs.readdirSync(path.dirname(filename)), ['L0.js']);
});

test('a stale cache is replaced only after a successful verified download', t => {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'reference bundle '));
  t.after(() => fs.rmSync(directory, {recursive: true, force: true}));
  const filename = path.join(directory, 'L0.js');
  const bundle = Buffer.from('new reference');
  const sha256 = crypto.createHash('sha256').update(bundle).digest('hex');
  fs.writeFileSync(filename, 'old reference');
  assert.throws(() => loadBundle(filename, {sha256, download: () => Buffer.from('wrong reference')}), /checksum mismatch/);
  assert.equal(fs.readFileSync(filename, 'utf8'), 'old reference');
  assert.throws(() => loadBundle(filename, {sha256, download: () => {throw new Error('network unavailable');}}), /network unavailable/);
  assert.equal(fs.readFileSync(filename, 'utf8'), 'old reference');
  assert.deepEqual(loadBundle(filename, {sha256, download: () => bundle}), bundle);
  let downloads = 0;
  loadBundle(filename, {sha256, refresh: true, download: () => { downloads++; return bundle; }});
  assert.equal(downloads, 1);
  assert.deepEqual(fs.readdirSync(directory), ['L0.js']);
});
