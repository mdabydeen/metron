'use strict';
// Runs metron. Nothing here needs VS Code, so it can be tested with node alone.
const { spawn, execFile } = require('node:child_process');
const path = require('node:path');

const permissions = [
  { label: 'Plan only', description: 'Read the code; change nothing', args: ['--plan'] },
  { label: 'Edit files', description: 'Apply edits without asking', args: ['--yes'] },
  { label: 'Edit files and run allowed commands', description: 'Also run allowed_commands from your metron config', args: ['--yes', '--yes-commands'] },
];

// projectRoot is the folder metron's file names are relative to.
function projectRoot(folder) {
  return new Promise(resolve => {
    execFile('git', ['rev-parse', '--show-toplevel'], { cwd: folder }, (error, stdout) => {
      resolve(error ? folder : path.normalize(stdout.trim()));
    });
  });
}

// run sends one request and resolves to metron's result, also when the request
// failed: result.ok is then false. It rejects if there is no result at all.
function run({ executable, folder, args, request, signal, onProgress = () => {} }) {
  return new Promise((resolve, reject) => {
    // No shell, so nothing in the request or the settings is run as one. An
    // interrupt lets metron stop its own commands.
    const child = spawn(executable, ['--input-json', '--json', ...args], { cwd: folder, signal, killSignal: 'SIGINT' });
    let stdout = '';
    let stderr = '';
    child.stdout.setEncoding('utf8').on('data', text => { stdout += text; });
    child.stderr.setEncoding('utf8').on('data', text => {
      text = text.replace(/\x1b\[[0-9;]*m/g, '');
      stderr += text;
      onProgress(text);
    });
    child.stdin.on('error', () => {}); // metron stopped before reading; close reports why
    child.on('error', reject);
    child.on('close', () => {
      try {
        resolve(JSON.parse(stdout));
      } catch {
        reject(new Error(stderr.trim() || 'metron gave no result'));
      }
    });
    child.stdin.end(JSON.stringify(request));
  });
}

module.exports = { permissions, projectRoot, run };
