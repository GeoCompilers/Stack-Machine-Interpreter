// Проверяет команды запуска: исходник и AST, форматы вывода, выбор референса и сохранность файлов при ошибках.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');

const root = path.resolve(__dirname, '..');
const script = path.join(__dirname, 'reference-ast.cjs');
const echo = {seq: {left: {read: 'x'}, right: {write: {var: 'x'}}}};
const declare = (names, body) => ({scope: {decls: names.map(name => ({name, spec: 'var'})), body}});
const interpreterEcho = declare(['x'], echo);

function fixture(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'reference workflow '));
  t.after(() => fs.rmSync(directory, {recursive: true, force: true}));
  const env = {...process.env, SOURCE: '', AST: '', CODE: '', INPUT: '', OUTPUT: '',
    REFERENCE: 'web', FORMAT: 'json', INTERPRETER: path.join(root, 'interpreter.exe'),
    COMPILER: path.join(root, 'compiler.exe'), STACK_MACHINE: path.join(root, 'main.exe')};
  function file(name, data) { const filename = path.join(directory, name); fs.writeFileSync(filename, data); return filename; }
  env.SOURCE = file('source with spaces.l0', 'valid source');
  env.INPUT = file('input with spaces.txt', '[1,"hello",[]]');
  function fakeBundle(program) { return `
    document.getElementById('parse').onclick = () => {
      const source = document.getElementById('input').value;
      if (source === 'invalid') {document.getElementById('message').value = 'syntax error'; return;}
      if (source === 'bad json') {document.getElementById('output').value = '{'; return;}
      if (source === 'bad ast') {document.getElementById('output').value = '[1]'; return;}
      document.getElementById('output').value = JSON.stringify(${JSON.stringify(program)});
      throw new Error('reference executed the source instead of stopping at AST');
    };
  `; }
  env.REFERENCE_JS = file('interpreter reference.js', fakeBundle(interpreterEcho));
  return {directory, env, file,
    forMode(mode, ast, names = []) {
      if (mode !== 'run') return ast;
      return file('declared '+path.basename(ast), JSON.stringify(declare(names, JSON.parse(fs.readFileSync(ast, 'utf8')))));
    },
    invoke(mode, overrides = {}) {
      return spawnSync(process.execPath, [script, mode], {env: {...env, ...overrides}, encoding: 'utf8', timeout: 15000});
    },
  };
}

function success(result) {
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stderr, '');
}

test('web: AST is saved intact in a path containing spaces without evaluating source', t => {
  const f = fixture(t);
  const target = path.join(f.directory, 'new directory', 'AST with spaces.json');
  success(f.invoke('ast', {AST: target}));
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), interpreterEcho);
  assert.equal(fs.readFileSync(f.env.SOURCE, 'utf8'), 'valid source');
  assert.deepEqual(fs.readdirSync(path.dirname(target)), ['AST with spaces.json']);
});

test('web: parse errors and malformed JSON do not replace existing AST', t => {
  const f = fixture(t);
  const target = f.file('existing.json', 'preserved');
  for (const source of ['invalid', 'bad json', 'bad ast']) {
    fs.writeFileSync(f.env.SOURCE, source);
    const result = f.invoke('ast', {AST: target});
    assert.notEqual(result.status, 0);
    assert.notEqual(result.stderr, '');
    assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
  }
});

test('source run uses generated AST and supports stdout and output file', t => {
  const f = fixture(t);
  let result = f.invoke('run');
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
  const target = path.join(f.directory, 'result file.txt');
  result = f.invoke('run', {OUTPUT: target});
  success(result);
  assert.equal(result.stdout, '');
  assert.equal(fs.readFileSync(target, 'utf8'), '[1, "hello", []]');
});

test('existing AST does not require any reference or source', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(interpreterEcho));
  const result = f.invoke('run', {SOURCE: '', AST: ast, REFERENCE: 'unused', REFERENCE_JS: '/missing', DOCKER: '/missing'});
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
});

test('a failed reference or interpreter preserves the result file', t => {
  const f = fixture(t);
  const target = f.file('result.txt', 'preserved');
  fs.writeFileSync(f.env.SOURCE, 'invalid');
  let result = f.invoke('run', {OUTPUT: target});
  assert.notEqual(result.status, 0);
  assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
  const ast = f.file('failure.json', '{"write":{"var":"undefined"}}');
  result = f.invoke('run', {SOURCE: '', AST: ast, OUTPUT: target});
  assert.equal(result.status, 1);
  assert.equal(result.stderr, 'ERROR: variable "undefined" is undefined\n');
  assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
});

test('invalid arguments, missing files and unknown backend are rejected', t => {
  const f = fixture(t);
  for (const [mode, env] of [
    ['ast', {SOURCE: ''}], ['ast', {AST: f.env.SOURCE}],
    ['ast', {REFERENCE: 'unknown'}], ['ast', {SOURCE: '/missing'}],
    ['run', {SOURCE: '', AST: ''}], ['run', {AST: 'also-provided'}],
    ['run', {INPUT: ''}], ['run', {INPUT: '/missing'}],
    ['run', {SOURCE: '', AST: '/missing'}], ['unknown', {}],
  ]) {
    const result = f.invoke(mode, env);
    assert.notEqual(result.status, 0);
    assert.notEqual(result.stderr, '');
  }
});

test('docker: source travels through stdin and errors with status 0 are rejected', t => {
  const f = fixture(t);
  const record = path.join(f.directory, 'docker call.json');
  const docker = f.file('fake docker', `#!/usr/bin/env node
    const fs = require('node:fs');
    if (process.argv[2] === 'image') process.exit(0);
    fs.writeFileSync(process.env.RECORD, JSON.stringify({args:process.argv.slice(2),source:fs.readFileSync(0,'utf8')}));
    process.stdout.write(process.env.REPLY);
    process.stderr.write(process.env.DIAGNOSTIC || '');
  `);
  fs.chmodSync(docker, 0o700);
  const target = path.join(f.directory, 'docker ast.json');
  const env = {REFERENCE: 'docker', DOCKER: docker, RECORD: record, REPLY: JSON.stringify(echo), AST: target,
    REFERENCE_IMAGE: 'example@sha256:pinned', REFERENCE_PLATFORM: 'linux/amd64'};
  const source = '{write("a b");}\n-- literal $HOME `command`';
  fs.writeFileSync(f.env.SOURCE, source);
  success(f.invoke('ast', env));
  const call = JSON.parse(fs.readFileSync(record, 'utf8'));
  assert.equal(call.source, source);
  assert.deepEqual(call.args, ['run', '--rm', '--pull=never', '-i', '--platform', 'linux/amd64', 'example@sha256:pinned', './L0', '.', '-input', '0']);
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), echo);
  const before = fs.readFileSync(target, 'utf8');
  let result = f.invoke('ast', {...env, DIAGNOSTIC: 'ERROR: syntax error'});
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /syntax error/);
  assert.equal(fs.readFileSync(target, 'utf8'), before);
  result = f.invoke('ast', {...env, REPLY: ''});
  assert.notEqual(result.status, 0);
  assert.equal(fs.readFileSync(target, 'utf8'), before);
});

test('docker image is pulled separately before AST capture when missing', t => {
  const f = fixture(t);
  const docker = f.file('fake docker', `#!/usr/bin/env node
    const fs = require('node:fs');
    fs.appendFileSync(process.env.RECORD, process.argv[2]+'\\n');
    if (process.argv[2] === 'image') process.exit(1);
    if (process.argv[2] === 'pull') {console.error('download progress');process.exit(0);}
    process.stdout.write(process.env.REPLY);
  `);
  fs.chmodSync(docker, 0o700);
  const record = f.file('docker log', '');
  const target = path.join(f.directory, 'ast.json');
  const result = f.invoke('ast', {REFERENCE: 'docker', DOCKER: docker, RECORD: record, REPLY: '"skip"', AST: target});
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), 'skip');
  assert.equal(fs.readFileSync(record, 'utf8'), 'image\npull\nrun\n');
});

test('make commands transport filenames containing shell metacharacters safely', t => {
  const f = fixture(t);
  const source = f.file('source "quoted" $name.l0', 'valid source');
  const target = path.join(f.directory, 'ast "quoted" $name.json');
  const result = spawnSync('make', ['--no-print-directory', 'ast', `SOURCE=${source}`, `AST=${target}`], {
    cwd: root, env: f.env, encoding: 'utf8', timeout: 15000,
  });
  success(result);
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), interpreterEcho);
});

test('make run writes only program results to stdout', t => {
  const f = fixture(t);
  const result = spawnSync('make', ['--no-print-directory', 'run', `SOURCE=${f.env.SOURCE}`, `INPUT=${f.env.INPUT}`], {
    cwd: root, env: f.env, encoding: 'utf8', timeout: 15000,
  });
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
});

test('web reference is the default in the wrapper and Make', t => {
  const f = fixture(t);
  const result = f.invoke('run', {REFERENCE: '', DOCKER: '/missing'});
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
  const env = {...f.env, DOCKER: '/missing'};
  delete env.REFERENCE;
  const make = spawnSync('make', ['--no-print-directory', 'run', `SOURCE=${f.env.SOURCE}`, `INPUT=${f.env.INPUT}`], {
    cwd: root, env, encoding: 'utf8', timeout: 15000,
  });
  success(make);
  assert.equal(make.stdout, '[1, "hello", []]');
});

test('a fresh checkout downloads the pinned bundle and ignores the old cache', t => {
  const f = fixture(t);
  const project = path.join(f.directory, 'isolated project');
  fs.mkdirSync(path.join(project, 'scripts'), {recursive: true});
  fs.mkdirSync(path.join(project, '.cache'));
  for (const name of ['reference-ast.cjs', 'reference-bundle.cjs', 'reference-runner.cjs']) {
    fs.copyFileSync(path.join(__dirname, name), path.join(project, 'scripts', name));
  }
  fs.writeFileSync(path.join(project, '.cache/L0.js'), 'throw new Error("old parser was loaded")');
  const bin = path.join(f.directory, 'bin');
  fs.mkdirSync(bin);
  const curl = path.join(bin, 'curl');
  fs.writeFileSync(curl, `#!/usr/bin/env node
    require('node:fs').writeFileSync(process.env.RECORD, JSON.stringify(process.argv.slice(2)));
    console.error('download unavailable'); process.exit(1);
  `, {mode: 0o700});
  const record = path.join(f.directory, 'download.json');
  const target = f.file('existing AST.json', 'preserved');
  for (const mode of ['ast', 'run', 'compile', 'run-sm', 'reference-js']) {
    const result = spawnSync(process.execPath, [path.join(project, 'scripts/reference-ast.cjs'), mode], {
      env: {...f.env, REFERENCE: '', REFERENCE_JS: '', AST: mode === 'ast' ? target : '', DOCKER: '/missing', RECORD: record, PATH: bin + path.delimiter + process.env.PATH},
      encoding: 'utf8', timeout: 15000,
    });
    assert.equal(result.status, 1);
    assert.equal(result.stdout, '');
    assert.equal(result.stderr, 'download unavailable\n');
    const args = JSON.parse(fs.readFileSync(record, 'utf8'));
    const commit = '6129b0a2b9a29efc7b54656b797cfcb7127ea3cd';
    assert.equal(args.at(-1), `https://raw.githubusercontent.com/dboulytchev/dboulytchev.github.io/${commit}/L0.js`);
    assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
    assert.equal(fs.existsSync(path.join(project, '.cache/L0-functions.js')), false);
    assert.equal(fs.existsSync(path.join(project, '.cache/L0-switch-sm.js')), false);
  }
});

test('compile accepts an existing AST without a reference and saves SM instructions', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  const target = path.join(f.directory, 'code "quoted" $name.json');
  success(f.invoke('compile', {SOURCE: '', AST: ast, CODE: target, REFERENCE: 'unused'}));
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), ['READ', {ST: 'x'}, {LD: 'x'}, 'WRITE']);
});

test('compiler accepts scopes from the current source parser', t => {
  const f = fixture(t);
  const target = f.file('compiled.json', 'preserved');
  success(f.invoke('compile', {CODE: target, INPUT: ''}));
  const instructions = JSON.parse(fs.readFileSync(target, 'utf8'));
  assert.deepEqual(instructions[0], {BEGIN: [0, 0]});
  assert(instructions.some(i => i.LD?.Glob === 'x'));
  const result = f.invoke('run-sm');
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
});

test('static function errors preserve an existing compiled file', t => {
  const f = fixture(t);
  const ast = f.file('invalid-function.json', JSON.stringify({scope: {
    decls: [{name: 'f', spec: {fun: {args: [], body: {write: {var: 'missing'}}}}}],
    body: 'skip',
  }}));
  const target = f.file('compiled.json', 'preserved');
  const result = f.invoke('compile', {SOURCE: '', AST: ast, CODE: target});
  assert.equal(result.status, 1);
  assert.match(result.stderr, /undefined variable "missing"/);
  assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
});

test('text compilation shows stack levels and optionally saves a listing', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  for (const source of [{SOURCE: '', AST: ast, REFERENCE: 'unused'}]) {
    const env = {...source, FORMAT: 'text', CODE: ''};
    const result = f.invoke('compile', env);
    success(result);
    assert(result.stdout.includes('READ                            --   1'));
    assert(result.stdout.includes('ST x                            --   0'));
    assert(result.stdout.includes('LD x                            --   1'));
    assert(result.stdout.includes('WRITE                           --   0'));
    const target = f.file('listing.txt', 'preserved');
    const saved = f.invoke('compile', {...env, CODE: target});
    success(saved);
    assert.equal(saved.stdout, '');
    assert.equal(fs.readFileSync(target, 'utf8'), result.stdout);
    const invalid = f.invoke('compile', {...env, FORMAT: 'invalid', CODE: target});
    assert.equal(invalid.status, 1);
    assert.equal(invalid.stdout, '');
    assert.equal(fs.readFileSync(target, 'utf8'), result.stdout);
  }
  const result = spawnSync('make', ['--no-print-directory', 'compile', 'SOURCE=', `AST=${ast}`, 'FORMAT=text', 'CODE='], {
    cwd: root, env: f.env, encoding: 'utf8', timeout: 15000,
  });
  success(result);
  assert(result.stdout.includes('WRITE                           --   0'));
});

test('text listing preference does not affect SM execution output', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  const result = f.invoke('run-sm', {SOURCE: '', AST: ast, FORMAT: 'text', REFERENCE: 'unused'});
  success(result);
  assert.equal(result.stdout, '[1, "hello", []]');
});

test('both routes execute their AST version without a reference', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  fs.writeFileSync(f.env.INPUT, '42');
  const env = {SOURCE: '', AST: ast, REFERENCE: 'unused'};
  for (const mode of ['run', 'run-sm']) {
    const result = f.invoke(mode, {...env, AST: f.forMode(mode, ast, ['x'])});
    success(result);
    assert.equal(result.stdout, '42');
  }
  const target = path.join(f.directory, 'result.txt');
  const result = f.invoke('run-sm', {...env, OUTPUT: target});
  success(result);
  assert.equal(result.stdout, '');
  assert.equal(fs.readFileSync(target, 'utf8'), '42');
});

test('both routes accept strings, quotes, unicode and mixed arrays from input', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  for (const [input, expected] of [
    ['[1,"hello",[]]', '[1, "hello", []]'],
    ['" a,b "', '" a,b "'], ['"a""b"', '"a"b"'], ['"я🙂"', '"я🙂"'], ['[]', '[]'],
    ['Pair(1,{2,3})', 'Pair (1, {2, 3})'], ['Leaf', 'Leaf'], ['{}', '{}'], ["'A'", '65'],
  ]) {
    fs.writeFileSync(f.env.INPUT, input);
    for (const mode of ['run', 'run-sm']) {
      const result = f.invoke(mode, {SOURCE: '', AST: f.forMode(mode, ast, ['x']), REFERENCE: 'unused'});
      success(result);
      assert.equal(result.stdout, expected);
    }
  }
});

test('switch runs through both routes and compiles to SM instructions', t => {
  const f = fixture(t);
  const ast = f.file('switch.json', JSON.stringify({switch: {
    scrutinee: {sexp: 'Pair', args: [{const: 1}, {const: 2}]},
    branches: [{pattern: {sexp: 'Pair', args: [
      {bind: {name: 'x', pattern: {wildcard: []}}},
      {bind: {name: 'y', pattern: {wildcard: []}}},
    ]}, branch: {write: {binop: '+', left: {var: 'x'}, right: {var: 'y'}}}}],
  }}));
  const env = {SOURCE: '', AST: ast, REFERENCE: 'unused'};
  for (const mode of ['run', 'run-sm']) {
    const result = f.invoke(mode, env);
    success(result);
    assert.equal(result.stdout, '3');
  }
  const target = f.file('existing.txt', 'preserved');
  success(f.invoke('compile', {...env, CODE: target}));
  const instructions = JSON.parse(fs.readFileSync(target, 'utf8'));
  assert(!instructions.includes('SCOPE'));
  assert(!instructions.includes('ENTER'));
  assert(!instructions.includes('LEAVE'));
  assert(instructions.some(i => i.ST?.Loc === 0));
  assert(instructions.some(i => i.LD?.Loc === 0));
  assert(instructions.some(i => i.PATT));
  success(f.invoke('run-sm', {...env, OUTPUT: target}));
  assert.equal(fs.readFileSync(target, 'utf8'), '3');
});

test('invalid switch preserves existing compiler and result files', t => {
  const f = fixture(t);
  const ast = f.file('invalid-switch.json', JSON.stringify({switch: {scrutinee: {const: 1}, branches: []}}));
  const target = f.file('existing.txt', 'preserved');
  for (const mode of ['compile', 'run-sm']) {
    const env = {SOURCE: '', AST: ast, REFERENCE: 'unused'};
    const failure = f.invoke(mode, {...env, CODE: target, OUTPUT: target});
    assert.equal(failure.status, 1);
    assert.equal(failure.stdout, '');
    assert.equal(failure.stderr, 'compile: AST: switch requires at least one branch\n');
    assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
  }
});

test('match failure discards pending output and preserves the result file', t => {
  const f = fixture(t);
  const ast = f.file('no-match.json', JSON.stringify({seq: {
    left: {write: {const: 7}},
    right: {switch: {scrutinee: {const: 1}, branches: [{pattern: 2, branch: 'skip'}]}},
  }}));
  const target = f.file('result.txt', 'preserved');
  for (const mode of ['run', 'run-sm']) {
    const result = f.invoke(mode, {SOURCE: '', AST: ast, OUTPUT: target});
    assert.equal(result.status, 1);
    assert.equal(result.stdout, '');
    assert.equal(result.stderr, 'ERROR: match failure on 1\n');
    assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
  }
});

test('both routes concatenate a value read from input', t => {
  const f = fixture(t);
  fs.writeFileSync(f.env.INPUT, '22');
  const ast = f.file('concat.json', JSON.stringify({seq: {
    left: {read: 'x'}, right: {write: {binop: '+', left: {string: 'value='}, right: {var: 'x'}}},
  }}));
  for (const mode of ['run', 'run-sm']) {
    const result = f.invoke(mode, {SOURCE: '', AST: f.forMode(mode, ast, ['x'])});
    success(result);
    assert.equal(result.stdout, '"value=22"');
  }
});

test('failed cyclic output preserves an existing output file in both routes', t => {
  const f = fixture(t);
  fs.writeFileSync(f.env.INPUT, '');
  const ast = f.file('cyclic.json', JSON.stringify({seq: {
    left: {assn: {dst: 'a', src: {array: [{const: 0}]}}},
    right: {seq: {
      left: {write: {var: 'a'}},
      right: {set: {dst: {var: 'a'}, idx: {const: 0}, value: {var: 'a'}}},
    }},
  }}));
  const target = f.file('result.txt', 'preserved');
  for (const mode of ['run', 'run-sm']) {
    const result = f.invoke(mode, {SOURCE: '', AST: f.forMode(mode, ast, ['a']), OUTPUT: target});
    assert.equal(result.status, 1);
    assert.equal(result.stdout, '');
    assert.equal(result.stderr, 'ERROR: cyclic array\n');
    assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
  }
});

test('reference and compiler failures preserve existing SM code and output', t => {
  const f = fixture(t);
  const target = f.file('result.json', 'preserved');
  const ast = f.file('invalid.json', '{"write":{"string":null}}');
  for (const mode of ['compile', 'run-sm']) {
    for (const provided of [false, true]) {
      fs.writeFileSync(f.env.SOURCE, 'invalid');
      const result = f.invoke(mode, {SOURCE: provided ? '' : f.env.SOURCE, AST: provided ? ast : '',
        CODE: target, OUTPUT: target});
      assert.equal(result.status, 1);
      assert.equal(result.stdout, '');
      assert.notEqual(result.stderr, '');
      assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
    }
  }
});

test('SM runtime errors discard partial output and preserve existing result', t => {
  const f = fixture(t);
  fs.writeFileSync(f.env.INPUT, '');
  const ast = f.file('failure.json', '{"seq":{"left":{"write":{"const":7}},"right":{"write":{"var":"missing"}}}}');
  const target = f.file('result.txt', 'preserved');
  const result = f.invoke('run-sm', {SOURCE: '', AST: ast, OUTPUT: target});
  assert.equal(result.status, 1);
  assert.equal(result.stdout, '');
  assert.match(result.stderr, /is undefined/);
  assert.equal(fs.readFileSync(target, 'utf8'), 'preserved');
});

test('compile rejects overwriting its input AST', t => {
  const f = fixture(t);
  const ast = f.file('provided.json', JSON.stringify(echo));
  const result = f.invoke('compile', {SOURCE: '', AST: ast, CODE: ast});
  assert.equal(result.status, 1);
  assert.deepEqual(JSON.parse(fs.readFileSync(ast, 'utf8')), echo);
});

test('make compile and run-sm support AST paths with spaces and dollar signs', t => {
  const f = fixture(t);
  fs.writeFileSync(f.env.INPUT, '42');
  const ast = f.file('AST "quoted" $name.json', JSON.stringify(echo));
  const target = path.join(f.directory, 'code "quoted" $name.json');
  let result = spawnSync('make', ['--no-print-directory', 'compile', `SOURCE=`, `AST=${ast}`, `CODE=${target}`], {
    cwd: root, env: {...f.env, REFERENCE: 'unused'}, encoding: 'utf8', timeout: 15000,
  });
  success(result);
  assert.equal(result.stdout, '');
  assert.deepEqual(JSON.parse(fs.readFileSync(target, 'utf8')), ['READ', {ST: 'x'}, {LD: 'x'}, 'WRITE']);
  result = spawnSync('make', ['--no-print-directory', 'run-sm', 'SOURCE=', `AST=${ast}`, `INPUT=${f.env.INPUT}`], {
    cwd: root, env: {...f.env, REFERENCE: 'unused'}, encoding: 'utf8', timeout: 15000,
  });
  success(result);
  assert.equal(result.stdout, '42');
});
