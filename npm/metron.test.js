"use strict";
const assert = require("node:assert");
const path = require("node:path");
const test = require("node:test");
const { binary } = require("./metron.js");

test("each supported platform has its own binary", () => {
  const bin = (...parts) => path.join(__dirname, "bin", ...parts);
  assert.equal(binary("darwin", "arm64"), bin("darwin_arm64", "metron"));
  assert.equal(binary("linux", "x64"), bin("linux_amd64", "metron"));
  assert.equal(binary("win32", "x64"), bin("windows_amd64", "metron.exe"));
});

test("other platforms have none", () => {
  assert.equal(binary("freebsd", "x64"), null);
  assert.equal(binary("linux", "ia32"), null);
});
