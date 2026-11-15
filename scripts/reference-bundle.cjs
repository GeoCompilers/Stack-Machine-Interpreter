// Загружает и кеширует закреплённый L0.js с проверкой SHA-256; предоставляет атомарное сохранение файлов.
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');

function saveFile(filename, contents) {
  const target = path.resolve(filename);
  fs.mkdirSync(path.dirname(target), {recursive: true});
  const directory = fs.mkdtempSync(path.join(path.dirname(target), '.reference-ast-'));
  try {
    const temporary = path.join(directory, 'contents');
    fs.writeFileSync(temporary, contents, {mode: 0o600});
    fs.renameSync(temporary, target);
  } finally {
    fs.rmSync(directory, {recursive: true, force: true});
  }
}

function loadBundle(filename, {sha256, refresh = false, download}) {
  const hash = data => crypto.createHash('sha256').update(data).digest('hex');
  if (!refresh) {
    try {
      const cached = fs.readFileSync(filename);
      if (hash(cached) === sha256) return cached;
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
  }
  const bundle = download();
  if (hash(bundle) !== sha256) throw new Error('Reference checksum mismatch; cached bundle was not replaced');
  saveFile(filename, bundle);
  return bundle;
}

module.exports = {loadBundle, saveFile};
