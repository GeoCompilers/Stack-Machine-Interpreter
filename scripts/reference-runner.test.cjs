// Проверяет изоляцию запусков референса, выбор режима, остановку после получения AST, кодировки и ограничение времени.
const test = require('node:test');
const assert = require('node:assert/strict');
const {runReference} = require('./reference-runner.cjs');

test('reference calls have independent state and select the requested mode and format', () => {
  const bundle = `
    let counter = 0;
    document.getElementById('parse').onclick = () => {
      counter++;
      document.getElementById('output').value = JSON.stringify({
        title: document.getElementById('title').text,
        source: document.getElementById('input').value,
        input: document.getElementById('args').value,
        json: document.getElementById('JSON').checked,
        counter,
      });
      document.getElementById('res').value = 'result';
    };
  `;
  for (const mode of ['eval', 'sm']) for (const format of ['json', 'text']) {
    const result = runReference(bundle, {mode, format, source: 'source', input: ''});
    const program = JSON.parse(result.program);
    assert.equal(program.title, mode === 'eval' ? 'Simple Imperative Language Reference Interpreter' : 'Abstract Machine Compiler/Interpreter');
    assert.equal(program.source, 'source');
    assert.equal(program.input, '');
    assert.equal(program.json, format === 'json');
    assert.equal(program.counter, 1);
    assert.equal(result.output, 'result');
    assert.equal(result.message, '');
  }
});

test('AST capture stops before execution but regular calls propagate execution failures', () => {
  const bundle = `document.getElementById('parse').onclick = () => {
    document.getElementById('output').value = '{"write":{"const":1}}';
    throw new Error('program executed');
  };`;
  const result = runReference(bundle, {source: 'source', astOnly: true});
  assert.equal(result.program, '{"write":{"const":1}}');
  assert.equal(result.output, '');
  assert.throws(() => runReference(bundle, {source: 'source'}), /program executed/);
  assert.throws(() => runReference(`throw new Error('initialization failed')`, {source: '', astOnly: true}), /initialization failed/);
});

test('parse diagnostics and browser text encoders are preserved', () => {
  const invalid = runReference(`document.getElementById('parse').onclick = () => {
    document.getElementById('message').value = 'syntax error';
  };`, {source: 'invalid'});
  assert.deepEqual(invalid, {program: '', output: '', message: 'syntax error'});
  const decoded = runReference(`document.getElementById('parse').onclick = () => {
    document.getElementById('res').value = new TextDecoder().decode(new Uint8Array([239,187,191,65,255]));
  };`, {source: ''});
  assert.equal(decoded.output, 'A�');
});

test('reference execution has a timeout', () => {
  assert.throws(() => runReference(`document.getElementById('parse').onclick = () => {while(true){}}`, {
    source: '', timeout: 20,
  }), /Script execution timed out/);
});
