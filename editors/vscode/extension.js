'use strict';
const path = require('node:path');
const vscode = require('vscode');
const metron = require('./metron');

// maxDiagnostics bounds what is sent to the model with a request.
const maxDiagnostics = 20;

function activate(context) {
  const output = vscode.window.createOutputChannel('Metron');
  const problems = vscode.languages.createDiagnosticCollection('metron');
  let changed = [];
  let running = false;

  async function runOnSelection() {
    const editor = vscode.window.activeTextEditor;
    const folder = editor && vscode.workspace.getWorkspaceFolder(editor.document.uri);
    if (!folder || editor.document.uri.scheme !== 'file') {
      vscode.window.showErrorMessage('Open a file from your project first.');
      return;
    }
    if (running) {
      vscode.window.showInformationMessage('Metron is already working on a request.');
      return;
    }
    const { document, selection } = editor;
    const task = await vscode.window.showInputBox({ title: 'Metron', prompt: 'What should it do?' });
    if (!task) return;
    const permission = await vscode.window.showQuickPick(metron.permissions, { title: 'What may Metron do?' });
    if (!permission) return;
    if (document.isDirty && permission.args.includes('--yes')) {
      vscode.window.showErrorMessage('Save the file first, so that Metron edits what you see.');
      return;
    }

    const request = { task };
    if (!selection.isEmpty) {
      request.selection = { path: document.fileName, start_line: selection.start.line + 1, text: document.getText(selection) };
    }
    request.diagnostics = vscode.languages.getDiagnostics(document.uri)
      .filter(d => d.source !== 'metron' && (selection.isEmpty || d.range.intersection(selection)))
      .slice(0, maxDiagnostics)
      .map(d => ({ path: document.fileName, line: d.range.start.line + 1, message: d.message }));

    running = true;
    output.clear();
    output.show(true);
    problems.clear();
    changed = [];
    try {
      const root = await metron.projectRoot(folder.uri.fsPath);
      const result = await vscode.window.withProgress(
        { location: vscode.ProgressLocation.Notification, title: 'Metron', cancellable: true },
        (_, token) => {
          const abort = new AbortController();
          token.onCancellationRequested(() => abort.abort());
          return metron.run({
            executable: vscode.workspace.getConfiguration('metron').get('executable'),
            folder: folder.uri.fsPath, args: permission.args, request, signal: abort.signal,
            onProgress: text => output.append(text),
          });
        });
      output.appendLine(result.answer);
      changed = result.files_changed.map(file => ({ label: file, uri: vscode.Uri.file(path.join(root, file)) }));
      showProblems(root, result.diagnostics);
      if (!result.ok) {
        output.appendLine(result.error);
        vscode.window.showWarningMessage(`Metron did not finish: ${result.error}`);
      } else if (changed.length > 0) {
        const choice = await vscode.window.showInformationMessage(`Metron changed ${changed.length} file(s).`, 'Open');
        if (choice) await openChanged();
      }
    } catch (error) {
      if (error.name !== 'AbortError') vscode.window.showErrorMessage(`Metron: ${error.message}`);
    } finally {
      running = false;
    }
  }

  function showProblems(root, diagnostics) {
    const byFile = new Map();
    for (const d of diagnostics) {
      const at = new vscode.Position(Math.max(d.line - 1, 0), Math.max((d.column || 1) - 1, 0));
      const problem = new vscode.Diagnostic(new vscode.Range(at, at), d.message);
      problem.source = 'metron';
      byFile.set(d.path, [...(byFile.get(d.path) || []), problem]);
    }
    for (const [file, list] of byFile) problems.set(vscode.Uri.file(path.join(root, file)), list);
  }

  async function openChanged() {
    if (changed.length === 0) {
      vscode.window.showInformationMessage('The last request changed no files.');
      return;
    }
    const choice = changed.length === 1 ? changed[0] : await vscode.window.showQuickPick(changed, { title: 'Changed files' });
    if (choice) await vscode.window.showTextDocument(choice.uri);
  }

  context.subscriptions.push(output, problems,
    vscode.commands.registerCommand('metron.run', runOnSelection),
    vscode.commands.registerCommand('metron.openChanged', openChanged));
}

module.exports = { activate };
