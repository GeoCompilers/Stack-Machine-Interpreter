// Обслуживает команды Make: получает AST через референс, запускает наши программы и сохраняет результаты.
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const {spawnSync} = require('node:child_process');
const {loadBundle, saveFile, reference} = require('./reference-bundle.cjs');
const {ensureStack, runReference} = require('./reference-runner.cjs');

const root = path.resolve(__dirname, '..');
const defaultReference = path.join(root, '.cache', reference.filename);

function required(name) {
  const value = process.env[name];
  if (!value) throw new Error(`${name} is required; see make help`);
  return value;
}

function execute(command, args, options = {}) {
  const result = spawnSync(command, args, {
    encoding: 'utf8', maxBuffer: 16 * 1024 * 1024, ...options,
  });
  if (result.error) throw new Error(`${command}: ${result.error.message}`);
  if (result.status !== 0) {
    const error = new Error(String(result.stderr || '').trim() || `${command} exited with ${result.status ?? result.signal}`);
    error.reported = options.stdio === 'inherit' || (Array.isArray(options.stdio) && options.stdio[2] === 2);
    error.status = result.status;
    throw error;
  }
  return result;
}

function webBundle(refresh = false) {
  const filename = process.env.REFERENCE_JS || defaultReference;
  if (!refresh && path.resolve(filename) !== defaultReference) return fs.readFileSync(filename, 'utf8');
  return loadBundle(filename, {
    sha256: reference.sha256, refresh,
    download: () => execute('curl', ['-fLsS', '--max-time', '30', reference.url], {encoding: null}).stdout,
  }).toString('utf8');
}

function fromWeb(source) {
  const result = runReference(webBundle(), {source, astOnly: true, timeout: 10000});
  if (!result.program) throw new Error(result.message || 'Reference did not produce an AST');
  return result.program;
}

function generate(sourcePath) {
  const source = fs.readFileSync(sourcePath, 'utf8');
  const raw = fromWeb(source);
  let ast;
  try { ast = JSON.parse(raw); }
  catch { throw new Error('Reference did not return valid JSON AST'); }
  if (ast !== 'skip' && (!ast || typeof ast !== 'object' || Array.isArray(ast))) {
    throw new Error('Reference did not return a statement AST');
  }
  return JSON.stringify(ast, null, 2) + '\n';
}

function main() {
  const mode = process.argv[2];
  if (!['ast', 'run', 'compile', 'run-sm', 'reference-js'].includes(mode)) {
    throw new Error('Usage: reference-ast.cjs ast|run|compile|run-sm|reference-js (paths from make variables)');
  }
  if (mode === 'reference-js') {
    webBundle(true);
    return;
  }
  if (mode === 'ast') {
    const source = required('SOURCE');
    const target = process.env.AST || path.join(root, '.cache/program.ast.json');
    if (path.resolve(source) === path.resolve(target)) throw new Error('SOURCE and AST must be different files');
    saveFile(target, generate(source));
    return;
  }
  const source = process.env.SOURCE;
  const ast = process.env.AST;
  if ((!source && !ast) || (source && ast)) throw new Error('Provide exactly one of SOURCE or AST');
  const input = mode === 'compile' ? null : required('INPUT');
  if (input) fs.accessSync(input, fs.constants.R_OK);
  const format = mode === 'compile' ? process.env.FORMAT || 'json' : 'json';
  if (!['json', 'text'].includes(format)) throw new Error('FORMAT must be json or text');
  const target = mode === 'compile' ? process.env.CODE || (format === 'json' ? path.join(root, '.cache/program.sm.json') : null) : process.env.OUTPUT;
  if (target && [source, ast, input].filter(Boolean).some(file => path.resolve(file) === path.resolve(target))) {
    throw new Error('Output must differ from SOURCE, AST and INPUT');
  }
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'l0-ast-'));
  try {
    const code = source ? path.join(directory, 'program.json') : ast;
    if (source) fs.writeFileSync(code, generate(source), {mode: 0o600});
    if (mode === 'run') {
      const binary = process.env.INTERPRETER || path.join(root, 'interpreter.exe');
      const args = ['-code', code, '-input', input];
      if (target) args.push('-output', target);
      execute(binary, args, {stdio: 'inherit'});
    } else {
      const compiler = process.env.COMPILER || path.join(root, 'compiler.exe');
      const instructions = execute(compiler, ['-code', code, '-format', format]).stdout;
      if (mode === 'compile') {
        if (target) saveFile(target, instructions);
        else process.stdout.write(instructions);
      } else {
        const smCode = path.join(directory, 'program.sm.json');
        fs.writeFileSync(smCode, instructions, {mode: 0o600});
        const machine = process.env.STACK_MACHINE || path.join(root, 'main.exe');
        const result = execute(machine, ['-code', smCode, '-input', input]).stdout;
        if (target) saveFile(target, result);
        else process.stdout.write(result);
      }
    }
  } finally {
    fs.rmSync(directory, {recursive: true, force: true});
  }
}

try {
  ensureStack();
  main();
} catch (error) {
  if (!error.reported) console.error(error.message || String(error));
  process.exitCode = error.status > 0 ? error.status : 1;
}
