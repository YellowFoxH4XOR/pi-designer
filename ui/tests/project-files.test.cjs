const { test } = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { runInNewContext } = require('node:vm');
const ts = require('typescript');

const exports_ = {};
runInNewContext(ts.transpileModule(readFileSync('src/state.ts', 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText, { exports: exports_, require: () => ({}) });
const { pageFiles, sourceFile } = exports_;
const list = (v) => Array.from(v);

test('a React app shows its built page and opens on its source', () => {
  const app = ['dist/index.html', 'index.html', 'package.json', 'src/App.tsx', 'src/main.tsx'];
  assert.deepEqual(list(pageFiles(app)), ['dist/index.html']);
  assert.equal(sourceFile('dist/index.html', app), 'src/App.tsx');
  const nested = app.map((f) => `site/${f}`);
  assert.deepEqual(list(pageFiles(nested)), ['site/dist/index.html']);
  assert.equal(sourceFile('site/dist/index.html', nested), 'site/src/App.tsx');
  // Not built yet: the shell is all there is.
  assert.deepEqual(list(pageFiles(app.slice(1))), ['index.html']);
});

test('plain HTML projects are unchanged', () => {
  const files = ['about.html', 'index.html', 'styles.css', 'docs/index.html'];
  assert.deepEqual(list(pageFiles(files)), ['about.html', 'index.html', 'docs/index.html']);
  assert.equal(sourceFile('index.html', files), 'index.html');
  assert.equal(sourceFile('about.html', files), 'about.html');
});
