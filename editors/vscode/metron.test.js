'use strict';
// Runs the real metron against a stand-in model server.
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const http = require('node:http');
const os = require('node:os');
const path = require('node:path');
const { before, after, test } = require('node:test');
const { permissions, projectRoot, run } = require('./metron');

const temp = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'metron-vscode-')));
const project = path.join(temp, 'project');
const file = path.join(project, 'src', 'a.txt');
const executable = path.join(temp, process.platform === 'win32' ? 'metron.exe' : 'metron');
const edit = { function: { name: 'edit_file', arguments: { path: 'src/a.txt', search: 'one', replace: 'two' } } };
let server;
let requests = [];
let hang; // called once metron drops a request left unanswered

before(async () => {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  execFileSync('git', ['init', '-q'], { cwd: project });
  execFileSync('go', ['build', '-o', executable, './cmd/metron'], { cwd: path.join(__dirname, '..', '..') });
  // The stand-in asks for one edit, then finishes.
  server = http.createServer((req, res) => {
    let body = '';
    req.on('data', chunk => { body += chunk; }).on('end', () => {
      const { messages } = JSON.parse(body);
      requests.push(messages);
      if (hang) { res.on('close', hang); return; }
      const last = messages.at(-1).role === 'tool';
      res.end(JSON.stringify({ message: last ? { role: 'assistant', content: 'Done.' } : { role: 'assistant', tool_calls: [edit] }, done: true }));
    });
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const config = path.join(temp, 'config.json');
  fs.writeFileSync(config, '{"edit_format":"search_replace"}');
  process.env.METRON_CONFIG = config;
  process.env.OLLAMA_HOST = `http://127.0.0.1:${server.address().port}/api/chat`;
});

after(() => {
  server.closeAllConnections();
  server.close();
  fs.rmSync(temp, { recursive: true });
});

function request(permission, extra = {}) {
  requests = [];
  fs.writeFileSync(file, 'one\n');
  return run({
    executable, folder: path.dirname(file), args: permission.args, ...extra,
    request: { task: 'change it', selection: { path: file, start_line: 1, text: 'one' }, diagnostics: [{ path: file, line: 1, message: 'is wrong' }] },
  });
}

test('an edit is made and reported', async () => {
  let progress = '';
  const result = await request(permissions[1], { onProgress: text => { progress += text; } });
  assert.equal(result.ok, true, result.error);
  assert.equal(result.answer, 'Done.');
  assert.deepEqual(result.diagnostics, []);
  assert.equal(fs.readFileSync(file, 'utf8'), 'two\n');
  // This is how the extension finds the file to open.
  assert.equal(path.join(await projectRoot(path.dirname(file)), result.files_changed[0]), file);
  assert.match(progress, /executing: edit_file/);
  assert.doesNotMatch(progress, /\x1b/);
  assert.match(requests[0].at(-1).content, /from src\/a\.txt line 1[^]*src\/a\.txt:1: is wrong/);
});

test('plan only changes nothing', async () => {
  const result = await request(permissions[0]);
  assert.deepEqual(result.files_changed, []);
  assert.equal(fs.readFileSync(file, 'utf8'), 'one\n');
});

test('a request metron refuses is an error with its reason', async () => {
  await assert.rejects(run({ executable, folder: project, args: [], request: { task: ' ' } }), /needs a task/);
  await assert.rejects(run({ executable: path.join(temp, 'missing'), folder: project, args: [], request: {} }), /ENOENT/);
});

test('cancelling stops metron', async () => {
  const stopped = new Promise(resolve => { hang = resolve; });
  const abort = new AbortController();
  const running = request(permissions[1], { signal: abort.signal });
  while (requests.length === 0) await new Promise(resolve => setTimeout(resolve, 20));
  abort.abort();
  await assert.rejects(running, { name: 'AbortError' });
  await stopped;
  hang = undefined;
});

test('a folder outside git is its own root', async () => {
  assert.equal(await projectRoot(temp), temp);
});
