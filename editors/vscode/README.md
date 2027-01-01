# Metron for VS Code

Select some code, run **Metron: Run on Selection** from the command palette and say what you want.
Each time, you choose what metron may do:

- **Plan only** reads the code and changes nothing.
- **Edit files** applies edits without asking.
- **Edit files and run allowed commands** also runs `allowed_commands` from your metron config.

The answer appears in the Metron output panel. Anything your `verification_commands` report shows up
in the Problems panel, and **Metron: Open Changed File** opens what was edited. The selected text and
up to 20 problems VS Code shows for it are sent to the model with your request.

## Install

You need `metron` later than v0.3.0 on your `PATH`, or its location in the `metron.executable`
setting. The extension is not in the Marketplace, so build it from this folder:

```bash
npx @vscode/vsce package --skip-license
code --install-extension metron-0.1.0.vsix
```

It runs only in workspaces you trust, and a project cannot choose the program it starts.

## Test

`node --test` runs it against a real metron and a stand-in model server. It needs Go and git.
