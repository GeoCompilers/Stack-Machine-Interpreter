// Запускает L0.js в изолированном окружении с имитацией браузера для получения AST и результатов.
const vm = require('node:vm');
const {spawnSync} = require('node:child_process');

function ensureStack() {
  if (process.execArgv.includes('--stack-size=4096')) return;
  const child = spawnSync(process.execPath, ['--stack-size=4096', ...process.argv.slice(1)], {stdio: 'inherit'});
  if (child.error) throw child.error;
  process.exit(child.status ?? 1);
}

function runReference(bundle, {source, input = '0', astOnly = false, timeout = 5000}) {
  const elements = Object.fromEntries(['title', 'input', 'output', 'message', 'args', 'res', 'parse', 'JSON'].map(id => [id, {
    tagName: id === 'title' ? 'TITLE' : id === 'parse' ? 'BUTTON' : id === 'JSON' ? 'INPUT' : 'TEXTAREA',
    value: '', checked: true,
  }]));
  elements.title.text = 'Simple Imperative Language Reference Interpreter';
  elements.input.value = source;
  elements.args.value = input;
  let program = '';
  if (astOnly) {
    Object.defineProperty(elements.output, 'value', {
      get() { return program; },
      set(value) {
        if (value) { program = value; throw new Error('AST captured'); }
      },
    });
  }
  const context = vm.createContext({document: {getElementById: id => elements[id]}, console, TextEncoder, TextDecoder});
  vm.runInContext(bundle, context, {timeout});
  try {
    vm.runInContext("document.getElementById('parse').onclick({preventDefault(){}})", context, {timeout});
  } catch (error) {
    if (!astOnly || !program) throw error;
  }
  return {program: elements.output.value, output: elements.res.value, message: elements.message.value};
}

module.exports = {ensureStack, runReference};
