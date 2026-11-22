// Загружает и кеширует закреплённый L0.js с проверкой SHA-256; предоставляет атомарное сохранение файлов.
const crypto = require('node:crypto');
const fs = require('node:fs');
const path = require('node:path');

const reference = {
  filename: 'L0-functions.js',
  url: 'https://raw.githubusercontent.com/dboulytchev/dboulytchev.github.io/6129b0a2b9a29efc7b54656b797cfcb7127ea3cd/L0.js',
  sha256: '305d573fedce2e7bc58ee5bd2954ecdbbd27db9ff7b5111315691fce45ef9cf7',
};

// Only used to reproduce archived fixtures, never selected by execution mode.
const historicalReferences = [{
  filename: 'L0-switch-sm.js',
  url: 'https://raw.githubusercontent.com/dboulytchev/dboulytchev.github.io/6c8a9e3f7532dbf5fe9aa98775422d15cb153095/L0.js',
  sha256: '818789915c149d7a615ff1bc69dbc396f1027a4ac6cf9a82809784e338823378',
}];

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

module.exports = {loadBundle, saveFile, reference, historicalReferences};
