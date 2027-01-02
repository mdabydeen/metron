# metron

A terminal coding agent for local models. It reads your code through narrow, size-limited tools
instead of whole files, and asks before it changes anything.

```bash
npm install -g @mdabydeen/metron
metron --setup
```

You also need `git`, [ripgrep](https://github.com/BurntSushi/ripgrep) and a local model server such
as [Ollama](https://ollama.com). Universal Ctags is needed for projects not written in Go.
`metron --doctor` checks your setup.

This package contains the binaries from the GitHub release for macOS, Linux and Windows, on x64 and
arm64. It runs no install script. The full documentation is on
[GitHub](https://github.com/mdabydeen/metron#readme).
