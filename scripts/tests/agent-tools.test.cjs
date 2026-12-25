const { test } = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const ts = require('../../ui/node_modules/typescript');

// Exercise the actual embedded extension without pi, rendering, or inference.
const source = fs.readFileSync(path.join(__dirname, '../../internal/agentext/pidesigner.ts'), 'utf8');
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ESNext, esModuleInterop: true } }).outputText;

function loadTools(options = {}) {
  const tools = new Map();
  const exports = {};
  const env = { PIDESIGNER_RENDERER: '/renderer', PIDESIGNER_RENDER_DIR: '/renders', ...options.env };
  const requireMock = (name) => {
    if (name === 'typebox') return { Type: new Proxy({}, { get: () => () => ({}) }) };
    if (name === 'node:fs/promises') return { realpath: options.realpath || (async p => p), readFile: async () => '', mkdir: async () => {}, stat: async () => ({ isFile: () => true }), unlink: async () => {} };
    if (name === 'node:child_process') return { execFile: (_file, args, _opts, cb) => { options.onRender?.(args); cb(null, '{"ok":true}'); } };
    return require(name);
  };
  vm.runInNewContext(compiled, { exports, require: requireMock, process: { env }, Promise, AbortSignal });
  exports.default({ registerTool: tool => tools.set(tool.name, tool) });
  return tools;
}
const ctx = { cwd: '/project' };

test('the extension registers exactly the plan and render tools', () => {
  assert.deepEqual([...loadTools().keys()].sort(), ['render_preview', 'todo_write']);
});

test('todo_write reports progress and returns the plan for the live status', async () => {
  const todos = [{ content: 'Lay out the hero', status: 'completed' }, { content: 'Write the pricing', status: 'in_progress' }, { content: 'Check mobile', status: 'pending' }];
  const result = await loadTools().get('todo_write').execute('t', { todos });
  assert.deepEqual(result.details.todos, todos);
  assert.match(result.content[0].text, /1\/3 completed; in progress: Write the pricing/);
});

test('render_preview stops after its four-render budget', async () => {
  const tool = loadTools().get('render_preview');
  for (let i = 0; i < 4; i++) await tool.execute('r', { viewport: 'mobile' }, undefined, undefined, ctx);
  await assert.rejects(() => tool.execute('r', { viewport: 'mobile' }, undefined, undefined, ctx), /Render budget used \(4\/4\)/);
});

test('render_preview refuses files outside the project, including symlinks', async () => {
  let renders = 0;
  const tool = loadTools({ realpath: async p => p === '/project/linked.html' ? '/outside.html' : p, onRender: () => renders++ }).get('render_preview');
  for (const entry of ['../outside.html', 'linked.html']) {
    await assert.rejects(() => tool.execute('r', { path: entry, viewport: 'web' }, undefined, undefined, ctx), /outside the project/);
  }
  assert.equal(renders, 0);
});
