const { test, after } = require("node:test");
const assert = require("node:assert/strict");
const { mkdtempSync, rmSync } = require("node:fs");
const { tmpdir } = require("node:os");
const { join } = require("node:path");
const { execFileSync } = require("node:child_process");

const dir = mkdtempSync(join(tmpdir(), "pi-agent-choice-tests-"));
execFileSync(process.execPath, ["node_modules/typescript/bin/tsc", "src/agent-choice.ts", "--module", "commonjs", "--target", "es2022", "--skipLibCheck", "--outDir", dir]);
const { chosenAgent } = require(join(dir, "agent-choice.js"));
after(() => rmSync(dir, { recursive: true, force: true }));
const agent = (id, installed) => ({ id, installed });

test("the chosen agent is used while it is installed", () => {
  assert.equal(chosenAgent([agent("pi", true), agent("claude", true)], "claude").id, "claude");
});
test("an uninstalled choice falls back to pi, then to any installed agent", () => {
  assert.equal(chosenAgent([agent("claude", false), agent("pi", true)], "claude").id, "pi");
  assert.equal(chosenAgent([agent("pi", false), agent("codex", true)], "").id, "codex");
  assert.equal(chosenAgent([agent("pi", false)], ""), undefined);
});
