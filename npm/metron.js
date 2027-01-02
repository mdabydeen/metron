#!/usr/bin/env node
"use strict";

// Starts the metron binary for this machine.
const { spawn } = require("node:child_process");
const path = require("node:path");

const PLATFORMS = { darwin: "darwin", linux: "linux", win32: "windows" };
const ARCHS = { x64: "amd64", arm64: "arm64" };

// binary returns the path of the binary for a platform, or null if there is none.
function binary(platform, arch) {
  const os = PLATFORMS[platform];
  const cpu = ARCHS[arch];
  if (!os || !cpu) return null;
  return path.join(__dirname, "bin", `${os}_${cpu}`, os === "windows" ? "metron.exe" : "metron");
}

function main() {
  const file = binary(process.platform, process.arch);
  if (!file) {
    console.error(`metron has no build for ${process.platform} ${process.arch}`);
    process.exit(1);
  }
  const child = spawn(file, process.argv.slice(2), { stdio: "inherit" });
  // Ctrl-C reaches metron directly, which may only cancel a reply. This process
  // has to outlive it. Other signals come here alone, so they are passed on.
  const ignore = () => {};
  process.on("SIGINT", ignore);
  for (const signal of ["SIGTERM", "SIGHUP"]) process.on(signal, () => child.kill(signal));
  child.on("error", (err) => {
    console.error(`cannot start metron: ${err.message}`);
    process.exit(1);
  });
  child.on("exit", (code, signal) => {
    if (!signal) process.exit(code);
    process.removeAllListeners(signal);
    process.kill(process.pid, signal);
  });
}

if (require.main === module) main();
module.exports = { binary };
